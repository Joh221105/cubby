package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/Joh221105/cubby/internal/httpclient"
)

// ClientID is the Cubby GitHub App's client ID ("Cubby Launcher" on GitHub).
// It is public, so every build carries it; CUBBY_GITHUB_CLIENT_ID overrides it,
// e.g. to sign in with your own App.
var ClientID = "Iv23liO7POI65qZcA8hE"

// ConfiguredClientID returns the client ID to sign in with, or "" if this
// build has none.
func ConfiguredClientID() string {
	if id := os.Getenv("CUBBY_GITHUB_CLIENT_ID"); id != "" {
		return id
	}
	return ClientID
}

// Errors that end a sign-in.
var (
	// ErrRefreshRejected means GitHub definitely won't renew a sign-in: its
	// refresh token is used up, expired, or revoked.
	ErrRefreshRejected = errors.New("GitHub no longer accepts this sign-in")
	ErrCodeExpired     = errors.New("the sign-in code expired before it was entered; start again")
	ErrAccessDenied    = errors.New("sign-in was canceled on GitHub")
)

// DeviceFlow signs a user in with GitHub's device flow: Cubby shows a short
// code, the user enters it on github.com, and GitHub hands Cubby a token.
// Cubby never sees a password, and no client secret is involved, which a
// desktop app couldn't keep secret anyway.
type DeviceFlow struct {
	ClientID string
	Web      string // e.g. https://github.com
	HTTP     *http.Client
}

// NewDeviceFlow returns a flow for github.com, or for the URL in
// CUBBY_GITHUB_WEB_URL, which tests point at a local server.
func NewDeviceFlow(clientID string) *DeviceFlow {
	web := os.Getenv("CUBBY_GITHUB_WEB_URL")
	if web == "" {
		web = "https://github.com"
	}
	return &DeviceFlow{ClientID: clientID, Web: strings.TrimSuffix(web, "/"), HTTP: httpclient.New()}
}

var errNoClientID = errors.New("GitHub sign-in isn't set up in this build of Cubby")

// maxOAuthAnswer bounds how much of a sign-in answer is read.
const maxOAuthAnswer = 1 << 20

// DeviceCode is what the user needs to finish signing in on GitHub.
type DeviceCode struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"` // e.g. "WDJB-MJHT"
	VerificationURI string `json:"verification_uri"`
	ExpiresIn       int    `json:"expires_in"` // seconds
	Interval        int    `json:"interval"`   // seconds between polls
}

// Token is a user access token and the refresh token that renews it. Expiry
// and RefreshExpiry are zero for tokens that don't expire.
type Token struct {
	Access        string    `json:"access"`
	Refresh       string    `json:"refresh,omitempty"`
	Expiry        time.Time `json:"expiry"`
	RefreshExpiry time.Time `json:"refreshExpiry"`
	// Rejected means GitHub turned the refresh token down, so the sign-in is
	// over unless another process saves the token it got for it.
	Rejected bool `json:"rejected,omitempty"`
}

// Start asks GitHub for a code for the user to enter.
func (f *DeviceFlow) Start(ctx context.Context) (DeviceCode, error) {
	var resp struct {
		DeviceCode
		oauthError
	}
	err := f.post(ctx, "/login/device/code", url.Values{"client_id": {f.ClientID}}, &resp)
	switch {
	case err != nil:
	case resp.Code != "":
		err = resp.err()
	case resp.DeviceCode.DeviceCode == "":
		err = errors.New("GitHub didn't return a sign-in code")
	}
	return resp.DeviceCode, err
}

// Wait polls until the user has entered the code, then returns their token.
// It follows GitHub's rules: never faster than the given interval, five
// seconds slower after each slow_down.
func (f *DeviceFlow) Wait(ctx context.Context, code DeviceCode) (Token, error) {
	interval := time.Duration(code.Interval) * time.Second
	deadline := time.Now().Add(time.Duration(code.ExpiresIn) * time.Second)
	for {
		select {
		case <-ctx.Done():
			return Token{}, ctx.Err()
		case <-time.After(interval):
		}
		if code.ExpiresIn > 0 && time.Now().After(deadline) {
			return Token{}, ErrCodeExpired
		}
		resp, err := f.requestToken(ctx, url.Values{
			"client_id":   {f.ClientID},
			"device_code": {code.DeviceCode},
			"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
		})
		if err != nil {
			return Token{}, err
		}
		switch resp.Code {
		case "":
			return resp.token(time.Now())
		case "authorization_pending":
		case "slow_down":
			interval += 5 * time.Second
			if resp.Interval > 0 {
				interval = time.Duration(resp.Interval) * time.Second
			}
		case "expired_token", "token_expired":
			return Token{}, ErrCodeExpired
		case "access_denied":
			return Token{}, ErrAccessDenied
		default:
			return Token{}, resp.err()
		}
	}
}

// Refresh exchanges a refresh token for a new token. GitHub retires the old
// refresh token, so the caller must keep the new one. It returns
// ErrRefreshRejected if GitHub turned the refresh token down,
// ErrSignInUnusable if it won't refresh any for this build of Cubby, and
// other errors when trying again later could work.
func (f *DeviceFlow) Refresh(ctx context.Context, refresh string) (Token, error) {
	resp, err := f.requestToken(ctx, url.Values{
		"client_id":     {f.ClientID},
		"grant_type":    {"refresh_token"},
		"refresh_token": {refresh},
	})
	if errors.Is(err, errNoClientID) {
		return Token{}, fmt.Errorf("%w (%w)", ErrSignInUnusable, err)
	}
	if err != nil {
		return Token{}, err
	}
	switch resp.Code {
	case "":
		return resp.token(time.Now())
	case "incorrect_client_credentials", "invalid_client", "unauthorized_client", "unsupported_grant_type":
		return Token{}, fmt.Errorf("%w (%w)", ErrSignInUnusable, resp.err())
	case "bad_refresh_token", "invalid_grant":
		return Token{}, fmt.Errorf("%w (%w)", ErrRefreshRejected, resp.err())
	default:
		return Token{}, resp.err()
	}
}

// oauthError is the error part of GitHub's OAuth answers. GitHub sends it
// with status 200; the OAuth standard says 400 or 401.
type oauthError struct {
	Code        string `json:"error"`
	Description string `json:"error_description"`
}

// tokenResponse is GitHub's answer from the token endpoint.
type tokenResponse struct {
	oauthError
	AccessToken           string `json:"access_token"`
	RefreshToken          string `json:"refresh_token"`
	ExpiresIn             int    `json:"expires_in"`
	RefreshTokenExpiresIn int    `json:"refresh_token_expires_in"`
	Interval              int    `json:"interval"`
}

func (r tokenResponse) token(now time.Time) (Token, error) {
	if r.AccessToken == "" {
		return Token{}, errors.New("GitHub's sign-in answer had no token in it")
	}
	t := Token{Access: r.AccessToken, Refresh: r.RefreshToken}
	if r.ExpiresIn > 0 {
		t.Expiry = now.Add(time.Duration(r.ExpiresIn) * time.Second)
	}
	if r.RefreshTokenExpiresIn > 0 {
		t.RefreshExpiry = now.Add(time.Duration(r.RefreshTokenExpiresIn) * time.Second)
	}
	return t, nil
}

func (e oauthError) err() error {
	if e.Code == "device_flow_disabled" {
		return errors.New("GitHub sign-in isn't enabled for Cubby's GitHub App (turn on Device Flow in its settings)")
	}
	if e.Description != "" {
		return fmt.Errorf("GitHub sign-in failed: %s", e.Description)
	}
	return fmt.Errorf("GitHub sign-in failed: %s", e.Code)
}

func (f *DeviceFlow) requestToken(ctx context.Context, form url.Values) (tokenResponse, error) {
	var resp tokenResponse
	err := f.post(ctx, "/login/oauth/access_token", form, &resp)
	return resp, err
}

func (f *DeviceFlow) post(ctx context.Context, path string, form url.Values, v any) error {
	if f.ClientID == "" {
		return errNoClientID
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.Web+path, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Cubby")
	resp, err := f.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("reaching GitHub (check your internet connection): %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck // read-only
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxOAuthAnswer))
	if err != nil {
		return fmt.Errorf("reading GitHub's sign-in answer: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		var failed oauthError
		standard := resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized
		if !standard || json.Unmarshal(body, &failed) != nil || failed.Code == "" {
			return fmt.Errorf("GitHub sign-in answered %s", resp.Status)
		}
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("reading GitHub's sign-in answer: %w", err)
	}
	return nil
}

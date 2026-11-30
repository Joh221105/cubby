package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/zalando/go-keyring"
)

// CredentialStore keeps the signed-in user's token.
type CredentialStore interface {
	// Load returns the saved token, or ErrNotSignedIn.
	Load() (Token, error)
	Save(Token) error
	Delete() error
}

// Session is the signed-in GitHub user, if any. It is a TokenSource that
// refreshes the access token shortly before it expires.
type Session struct {
	Flow  *DeviceFlow
	Store CredentialStore

	mu sync.Mutex // one refresh at a time in this process; a refresh token works only once
}

// refreshMargin renews tokens this long before they expire, so a request
// never starts with a token that runs out partway.
const refreshMargin = 2 * time.Minute

const (
	// refreshTimeout bounds a refresh, which keeps going when its caller
	// gives up.
	refreshTimeout = 30 * time.Second
	// After GitHub rejects a refresh token, how long and how often to look
	// for the sign-in of another process that used it first.
	settleTime     = 1500 * time.Millisecond
	settleInterval = 100 * time.Millisecond
)

// Token returns a current access token, refreshing and saving it if it's
// about to expire. It returns ErrNotSignedIn when no one is signed in or the
// sign-in can no longer be renewed, which also forgets it. Any other error,
// such as being offline, leaves the sign-in as it was.
func (s *Session) Token(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	t, err := s.Store.Load()
	if err != nil {
		return "", err
	}
	if !t.needsRefresh() {
		return t.Access, nil
	}
	if !t.refreshable() {
		return "", errors.Join(ErrNotSignedIn, s.Store.Delete())
	}

	// Once GitHub has answered, the old refresh token is spent, so a caller
	// that gives up mustn't lose the new one.
	refreshCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), refreshTimeout)
	defer cancel()
	fresh, err := s.Flow.Refresh(refreshCtx, t.Refresh)
	switch {
	case err == nil:
		// Signing out, or in as someone else, during the refresh wins.
		if saved, err := s.Store.Load(); errors.Is(err, ErrNotSignedIn) {
			return "", err
		} else if err == nil && !saved.same(t) {
			return saved.Access, nil
		}
		return fresh.Access, s.Store.Save(fresh)
	case errors.Is(err, ErrRefreshRejected):
		return s.afterRejection(t, err)
	case time.Now().Before(t.Expiry):
		return t.Access, nil // good for a little longer
	default:
		return "", fmt.Errorf("renewing the GitHub sign-in: %w", err)
	}
}

// afterRejection decides whether a rejected refresh token ends the sign-in.
// The desktop app and the CLI share the saved sign-in, and a refresh token
// works once, so the usual reason is that the other one just used it and is
// about to save the token it got.
func (s *Session) afterRejection(rejected Token, cause error) (string, error) {
	for deadline := time.Now().Add(settleTime); ; time.Sleep(settleInterval) {
		saved, err := s.Store.Load()
		if err != nil {
			return "", err // signed out meanwhile, or the store can't be read
		}
		if !saved.same(rejected) {
			if saved.needsRefresh() {
				return "", fmt.Errorf("renewing the GitHub sign-in: %w", cause) // the next call refreshes it
			}
			return saved.Access, nil
		}
		if time.Now().After(deadline) {
			return "", errors.Join(ErrNotSignedIn, cause, s.Store.Delete())
		}
	}
}

// same reports whether t and u are the same sign-in. Their times can differ
// in how they're represented, so they aren't compared.
func (t Token) same(u Token) bool {
	return t.Access == u.Access && t.Refresh == u.Refresh
}

// needsRefresh reports whether t has expired or is about to.
func (t Token) needsRefresh() bool {
	return !t.Expiry.IsZero() && !time.Now().Add(refreshMargin).Before(t.Expiry)
}

// refreshable reports whether t can be renewed.
func (t Token) refreshable() bool {
	return t.Refresh != "" && (t.RefreshExpiry.IsZero() || !time.Now().After(t.RefreshExpiry))
}

// SignedIn reports whether a token is saved.
func (s *Session) SignedIn() bool {
	_, err := s.Store.Load()
	return err == nil
}

// SignIn saves the token a finished device flow returned.
func (s *Session) SignIn(t Token) error {
	return s.Store.Save(t)
}

// SignOut forgets the saved token.
func (s *Session) SignOut() error {
	return s.Store.Delete()
}

// TokenEnv names an access token to use instead of the saved sign-in, for
// scripts and CI.
const TokenEnv = "CUBBY_GITHUB_TOKEN"

// DefaultSession is the sign-in Cubby uses: the token in TokenEnv if it's
// set, and otherwise the one saved in the OS keychain.
func DefaultSession() *Session {
	var store CredentialStore = DefaultKeychain
	if token := os.Getenv(TokenEnv); token != "" {
		store = envToken(token)
	}
	return &Session{Flow: NewDeviceFlow(ConfiguredClientID()), Store: store}
}

// envToken is a token from TokenEnv. It can't be replaced or forgotten.
type envToken string

var errEnvToken = errors.New("signed in with " + TokenEnv + "; unset it to change accounts")

func (e envToken) Load() (Token, error) { return Token{Access: string(e)}, nil }
func (envToken) Save(Token) error       { return errEnvToken }
func (envToken) Delete() error          { return errEnvToken }

// Keychain stores the token in the OS credential store: the macOS Keychain or
// the Windows Credential Manager. It never touches Cubby's database.
type Keychain struct {
	Service string
	User    string
}

// DefaultKeychain is where Cubby keeps the GitHub sign-in.
var DefaultKeychain = Keychain{Service: "Cubby", User: "github"}

// Load returns the saved token, or ErrNotSignedIn.
func (k Keychain) Load() (Token, error) {
	data, err := keyring.Get(k.Service, k.User)
	if errors.Is(err, keyring.ErrNotFound) {
		return Token{}, ErrNotSignedIn
	}
	if err != nil {
		return Token{}, err
	}
	var t Token
	if err := json.Unmarshal([]byte(data), &t); err != nil || t.Access == "" {
		return Token{}, ErrNotSignedIn
	}
	return t, nil
}

// Save saves the token, replacing any previous one.
func (k Keychain) Save(t Token) error {
	data, err := json.Marshal(t)
	if err != nil {
		return err
	}
	return keyring.Set(k.Service, k.User, string(data))
}

// Delete removes the saved token, if any.
func (k Keychain) Delete() error {
	if err := keyring.Delete(k.Service, k.User); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	return nil
}

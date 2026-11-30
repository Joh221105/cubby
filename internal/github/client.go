package github

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/Joh221105/cubby/internal/archive"
	"github.com/Joh221105/cubby/internal/github/httpclient"
)

// Errors from GitHub that callers explain to the user.
var (
	// ErrNotFound means the repository doesn't exist or this user can't see
	// it; GitHub answers the same way for both, so private repositories
	// don't leak their existence.
	ErrNotFound = errors.New("not found on GitHub, or you don't have access to it")
	// ErrUnauthorized means GitHub rejected the saved sign-in.
	ErrUnauthorized = errors.New("GitHub didn't accept your sign-in; sign in again")
	// ErrRateLimited means too many requests were made without signing in.
	ErrRateLimited = errors.New("GitHub's rate limit was reached; try again later, or sign in to GitHub for a higher limit")
	// ErrNotSignedIn means no GitHub account is signed in.
	ErrNotSignedIn = errors.New("not signed in to GitHub")
)

// TokenSource supplies the signed-in user's access token, or ErrNotSignedIn.
type TokenSource interface {
	Token(ctx context.Context) (string, error)
}

// Client talks to the GitHub REST API. Without a token it can read public
// repositories only.
type Client struct {
	HTTP *http.Client
	API  string // e.g. https://api.github.com
	Auth TokenSource
	// MaxDownload is the largest source archive to accept, in compressed
	// bytes; 0 means DefaultMaxDownload.
	MaxDownload int64
}

// DefaultMaxDownload leaves room for far larger repositories than apps need,
// while stopping a download that would never end. What an archive unpacks to
// is limited separately, by the archive package.
const DefaultMaxDownload = 1 << 30

// maxAnswer bounds how much of an API answer is read.
const maxAnswer = 8 << 20

// NewClient returns a client for api.github.com, or for the URL in
// CUBBY_GITHUB_API_URL, which tests point at a local server.
func NewClient(auth TokenSource) *Client {
	api := os.Getenv("CUBBY_GITHUB_API_URL")
	if api == "" {
		api = "https://api.github.com"
	}
	return &Client{HTTP: httpclient.New(), API: strings.TrimSuffix(api, "/"), Auth: auth}
}

// Repository is what Cubby needs to know about a repository.
type Repository struct {
	FullName      string `json:"full_name"`
	Private       bool   `json:"private"`
	DefaultBranch string `json:"default_branch"`
	Owner         struct {
		Login string `json:"login"`
	} `json:"owner"`
}

// Resolved is a reference pinned to a commit.
type Resolved struct {
	Repository Repository
	// Ref is what was resolved: the requested tag, branch, or commit, or for
	// an empty request, the latest release's tag or the default branch.
	Ref string
	SHA string
}

// Resolve finds the commit a reference points to. An empty ref means the
// latest release, or the default branch if the repository has no releases.
func (c *Client) Resolve(ctx context.Context, r Ref) (Resolved, error) {
	who, err := c.identify(ctx)
	if err != nil {
		return Resolved{}, err
	}
	var repo Repository
	if err := c.getJSON(ctx, who, "/repos/"+r.FullName(), &repo); err != nil {
		return Resolved{}, err
	}
	if !repo.Private {
		who.lapsed = nil // "not found" in it now means that
	}
	ref := r.Ref
	if ref == "" {
		tag, err := c.latestReleaseTag(ctx, who, r)
		switch {
		case err == nil:
			ref = tag
		case errors.Is(err, ErrNotFound):
			ref = repo.DefaultBranch // no releases
		default:
			return Resolved{}, err
		}
	}
	sha, err := c.commitSHA(ctx, who, r, ref)
	if err != nil {
		return Resolved{}, err
	}
	return Resolved{Repository: repo, Ref: ref, SHA: sha}, nil
}

func (c *Client) latestReleaseTag(ctx context.Context, who *identity, r Ref) (string, error) {
	var release struct {
		TagName string `json:"tag_name"`
	}
	err := c.getJSON(ctx, who, "/repos/"+r.FullName()+"/releases/latest", &release)
	return release.TagName, err
}

// commitSHA resolves a tag, branch, or SHA to a full commit SHA.
func (c *Client) commitSHA(ctx context.Context, who *identity, r Ref, ref string) (string, error) {
	resp, err := c.get(ctx, who, "/repos/"+r.FullName()+"/commits/"+url.PathEscape(ref), "application/vnd.github.sha")
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return "", fmt.Errorf("%s has no tag, branch, or commit named %q: %w", r.FullName(), ref, ErrNotFound)
		}
		return "", err
	}
	defer resp.Body.Close() //nolint:errcheck // read-only
	sha, err := io.ReadAll(io.LimitReader(resp.Body, 100))
	return strings.TrimSpace(string(sha)), err
}

// Download fetches a commit's source and unpacks it into dst, which must not
// exist. It returns the folder holding the repository's files.
func (c *Client) Download(ctx context.Context, r Ref, sha, dst string) (string, error) {
	who, err := c.identify(ctx)
	if err != nil {
		return "", err
	}
	resp, err := c.get(ctx, who, "/repos/"+r.FullName()+"/tarball/"+sha, "")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close() //nolint:errcheck // read-only; errors surface through extraction
	body := httpclient.Limit(resp.Body, cmp.Or(c.MaxDownload, DefaultMaxDownload))
	if err := archive.ExtractTarGz(body, dst); err != nil {
		return "", fmt.Errorf("unpacking %s: %w", r.FullName(), err)
	}
	return archive.OnlyChild(dst) // GitHub wraps the files in "<owner>-<repo>-<sha>/"
}

// User returns the signed-in user's login.
func (c *Client) User(ctx context.Context) (string, error) {
	who, err := c.identify(ctx)
	if err != nil {
		return "", err
	}
	var user struct {
		Login string `json:"login"`
	}
	err = c.getJSON(ctx, who, "/user", &user)
	return user.Login, err
}

func (c *Client) getJSON(ctx context.Context, who *identity, path string, v any) error {
	resp, err := c.get(ctx, who, path, "application/vnd.github+json")
	if err != nil {
		return err
	}
	defer resp.Body.Close() //nolint:errcheck // read-only
	return json.NewDecoder(httpclient.Limit(resp.Body, maxAnswer)).Decode(v)
}

// identity is who one operation's requests are from.
type identity struct {
	token string // "" when no one is signed in
	// lapsed is why someone's sign-in can't be used, so token is "". Public
	// repositories can still be read.
	lapsed error
}

func (c *Client) identify(ctx context.Context) (*identity, error) {
	if c.Auth == nil {
		return &identity{}, nil
	}
	token, err := c.Auth.Token(ctx)
	switch {
	case errors.Is(err, ErrNotSignedIn):
		return &identity{}, nil
	case errors.Is(err, ErrCantRenew) || errors.Is(err, ErrSignInUnusable):
		return &identity{lapsed: err}, nil
	case err != nil:
		return nil, err
	}
	return &identity{token: token}, nil
}

// get sends a signed-in request when there's a token, and an anonymous one
// otherwise. Errors GitHub returns become the package's error values.
func (c *Client) get(ctx context.Context, who *identity, path, accept string) (*http.Response, error) {
	resp, err := c.send(ctx, path, accept, who.token)
	if err == nil && resp.StatusCode == http.StatusUnauthorized && who.token != "" {
		// Another Cubby process may have refreshed the sign-in since, which
		// retires the token just used.
		if again, tokenErr := c.Auth.Token(ctx); tokenErr == nil && again != who.token {
			_ = resp.Body.Close() // replaced by the retry's
			who.token = again
			resp, err = c.send(ctx, path, accept, who.token)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("reaching GitHub: %w", err)
	}
	if resp.StatusCode == http.StatusOK {
		return resp, nil
	}
	defer resp.Body.Close() //nolint:errcheck // the status is what matters
	switch {
	case who.lapsed != nil && (resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusUnauthorized):
		return nil, who.lapsed // it might have been allowed
	case resp.StatusCode == http.StatusNotFound:
		return nil, ErrNotFound
	case resp.StatusCode == http.StatusUnauthorized:
		return nil, ErrUnauthorized
	case (resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests) &&
		resp.Header.Get("X-RateLimit-Remaining") == "0":
		return nil, ErrRateLimited
	}
	var body struct {
		Message string `json:"message"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&body) // the message is a nicety
	return nil, fmt.Errorf("GitHub answered %s: %s", resp.Status, body.Message)
}

func (c *Client) send(ctx context.Context, path, accept, token string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.API+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Cubby")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return c.HTTP.Do(req)
}

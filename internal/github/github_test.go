package github_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Joh221105/cubby/internal/github"
	"github.com/Joh221105/cubby/internal/github/githubtest"
)

func TestParseRef(t *testing.T) {
	for in, want := range map[string]github.Ref{
		"john/serve":                                 {Owner: "john", Repo: "serve"},
		"github:john/serve@v1.2.0":                   {Owner: "john", Repo: "serve", Ref: "v1.2.0"},
		"github.com/john/serve":                      {Owner: "john", Repo: "serve"},
		"https://github.com/john/serve.git":          {Owner: "john", Repo: "serve"},
		"https://github.com/john/serve/":             {Owner: "john", Repo: "serve"},
		"https://github.com/john/serve/tree/feat/ui": {Owner: "john", Repo: "serve", Ref: "feat/ui"},
		"john/my.app_2@4f2a9c1":                      {Owner: "john", Repo: "my.app_2", Ref: "4f2a9c1"},
	} {
		got, err := github.ParseRef(in)
		if err != nil || got != want {
			t.Errorf("ParseRef(%q) = %+v, %v; want %+v", in, got, err, want)
		}
	}
	// Pasted links often carry spaces.
	if got, err := github.ParseRef("  john/serve\n"); err != nil || got.FullName() != "john/serve" {
		t.Errorf("ParseRef with spaces = %+v, %v", got, err)
	}
	if got, err := github.ParseRef("john/serve@क्\u200dष"); err != nil || got.Ref != "क्\u200dष" {
		t.Errorf("ParseRef with a joiner = %+v, %v", got, err)
	}
	// Joiners are part of how some languages are written.
	if got, err := github.ParseRef("john/serve@می\u200cخواهم"); err != nil || got.Ref != "می\u200cخواهم" {
		t.Errorf("ParseRef with a joiner = %+v, %v", got, err)
	}
	for _, bad := range []string{"john/serve@a\u0085b", "john/serve@a\u00a0b", "john/serve@a\u2028b", "john/serve@a\x7fb", "john/serve@v1\u202e2v",
		"john/serve@v\u200b1", "john/serve@v\ufeff1", "john/serve@v\u00ad1",
		"", "serve", "john/serve/extra", "john/..", "-john/serve", "john/serve@bad ref",
		"john/serve@..", "john/serve@a/../../b", "john/serve@v1\x00", "john/serve.git.git", "https://gitlab.com/john/serve"} {
		if _, err := github.ParseRef(bad); err == nil {
			t.Errorf("ParseRef(%q) succeeded", bad)
		}
	}
}

func TestInstallLinks(t *testing.T) {
	r := github.Ref{Owner: "john", Repo: "textbook", Ref: "v1"}
	link := r.InstallLink()
	if link != "cubby://install?ref=v1&repo=john%2Ftextbook" {
		t.Errorf("InstallLink() = %q", link)
	}
	if back, err := github.ParseInstallLink(link); err != nil || back != r {
		t.Errorf("ParseInstallLink(%q) = %+v, %v", link, back, err)
	}
	if back, err := github.ParseInstallLink("cubby://install?repo=john/textbook"); err != nil || back.FullName() != "john/textbook" {
		t.Errorf("ParseInstallLink without ref = %+v, %v", back, err)
	}
	for _, bad := range []string{"https://github.com/john/x", "cubby://other?repo=john/x", "cubby://install?repo=nope"} {
		if _, err := github.ParseInstallLink(bad); err == nil {
			t.Errorf("ParseInstallLink(%q) succeeded", bad)
		}
	}
}

func TestResolvePrefersTheLatestRelease(t *testing.T) {
	ctx := context.Background()
	gh := githubtest.New(t)
	gh.Push("john/serve", false, "main", "aaaaaaa1", files("v1"))
	gh.Push("john/serve", false, "v1.0.0", "bbbbbbb2", files("v1"))
	c := client(gh, nil)

	// No releases: the default branch.
	got, err := c.Resolve(ctx, github.Ref{Owner: "john", Repo: "serve"})
	if err != nil || got.Ref != "main" || got.SHA != "aaaaaaa1" {
		t.Errorf("Resolve() without releases = %+v, %v; want main", got, err)
	}

	gh.Release("john/serve", "v1.0.0")
	if got, err := c.Resolve(ctx, github.Ref{Owner: "john", Repo: "serve"}); err != nil || got.Ref != "v1.0.0" || got.SHA != "bbbbbbb2" {
		t.Errorf("Resolve() with a release = %+v, %v; want v1.0.0", got, err)
	}
	if got, err := c.Resolve(ctx, github.Ref{Owner: "john", Repo: "serve", Ref: "main"}); err != nil || got.SHA != "aaaaaaa1" {
		t.Errorf("Resolve(@main) = %+v, %v", got, err)
	}
	if _, err := c.Resolve(ctx, github.Ref{Owner: "john", Repo: "serve", Ref: "nope"}); !errors.Is(err, github.ErrNotFound) {
		t.Errorf("Resolve(@nope) error = %v, want ErrNotFound", err)
	}
}

func TestPrivateRepositoriesNeedASignIn(t *testing.T) {
	ctx := context.Background()
	gh := githubtest.New(t)
	gh.Push("john/textbook", true, "main", "ccccccc3", files("private"))
	ref := github.Ref{Owner: "john", Repo: "textbook"}

	if _, err := client(gh, nil).Resolve(ctx, ref); !errors.Is(err, github.ErrNotFound) {
		t.Errorf("anonymous Resolve() = %v, want ErrNotFound", err)
	}
	signedIn := client(gh, staticToken(githubtest.Token))
	got, err := signedIn.Resolve(ctx, ref)
	if err != nil || !got.Repository.Private || got.Repository.Owner.Login != "john" {
		t.Fatalf("signed-in Resolve() = %+v, %v", got, err)
	}

	dst := filepath.Join(t.TempDir(), "src")
	root, err := signedIn.Download(ctx, ref, got.SHA, dst)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(root, "cubby.toml")); err != nil || string(data) != "private" {
		t.Errorf("downloaded cubby.toml = %q, %v", data, err)
	}

	gh.Revoke("john/textbook")
	if _, err := signedIn.Resolve(ctx, ref); !errors.Is(err, github.ErrNotFound) {
		t.Errorf("Resolve() after losing access = %v, want ErrNotFound", err)
	}
}

func TestDeviceFlowSignsIn(t *testing.T) {
	ctx := context.Background()
	gh := githubtest.New(t)
	gh.PendingPolls = 2
	flow := &github.DeviceFlow{ClientID: "Iv1.test", Web: gh.URL, HTTP: http.DefaultClient}

	code, err := flow.Start(ctx)
	if err != nil || code.UserCode != "WDJB-MJHT" {
		t.Fatalf("Start() = %+v, %v", code, err)
	}
	token, err := flow.Wait(ctx, code)
	if err != nil || token.Access != githubtest.Token || token.Refresh == "" || token.Expiry.Before(time.Now()) {
		t.Fatalf("Wait() = %+v, %v; want a token after the pending polls", token, err)
	}

	if _, err := (&github.DeviceFlow{Web: gh.URL, HTTP: http.DefaultClient}).Start(ctx); err == nil {
		t.Error("Start() without a client ID succeeded")
	}
}

func TestSessionRefreshesExpiringTokens(t *testing.T) {
	ctx := context.Background()
	gh := githubtest.New(t)
	store := &memoryStore{}
	session := &github.Session{Flow: &github.DeviceFlow{ClientID: "Iv1.test", Web: gh.URL, HTTP: http.DefaultClient}, Store: store}

	if _, err := session.Token(ctx); !errors.Is(err, github.ErrNotSignedIn) {
		t.Errorf("Token() before signing in = %v, want ErrNotSignedIn", err)
	}

	// An access token about to expire is refreshed, and the new refresh token kept.
	if err := session.SignIn(github.Token{Access: "old", Refresh: "ghr_test", Expiry: time.Now().Add(time.Minute),
		RefreshExpiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if token, err := session.Token(ctx); err != nil || token != githubtest.Token {
		t.Errorf("Token() = %q, %v; want the refreshed token", token, err)
	}
	if saved, _ := store.Load(); saved.Refresh != "ghr_refreshed" {
		t.Errorf("saved refresh token = %q, want the new one", saved.Refresh)
	}

	// A sign-in whose refresh token has expired is over.
	if err := session.SignIn(github.Token{Access: "old", Refresh: "ghr_test", Expiry: time.Now().Add(-time.Hour),
		RefreshExpiry: time.Now().Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Token(ctx); !errors.Is(err, github.ErrNotSignedIn) || session.SignedIn() {
		t.Errorf("Token() with an expired refresh token = %v (signed in: %v), want ErrNotSignedIn", err, session.SignedIn())
	}
}

func TestRealPublicRepository(t *testing.T) {
	if os.Getenv("CUBBY_NETWORK_TESTS") == "" {
		t.Skip("set CUBBY_NETWORK_TESTS=1 to talk to github.com")
	}
	ctx := context.Background()
	c := &github.Client{HTTP: http.DefaultClient, API: "https://api.github.com"}
	ref := github.Ref{Owner: "octocat", Repo: "Hello-World"}
	got, err := c.Resolve(ctx, ref)
	if errors.Is(err, github.ErrRateLimited) {
		t.Skip(err)
	}
	if err != nil || len(got.SHA) != 40 || got.Repository.Private {
		t.Fatalf("Resolve() = %+v, %v", got, err)
	}
	root, err := c.Download(ctx, ref, got.SHA, filepath.Join(t.TempDir(), "src"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "README")); err != nil {
		t.Errorf("downloaded source has no README: %v", err)
	}
}

func client(gh *githubtest.Server, auth github.TokenSource) *github.Client {
	return &github.Client{HTTP: http.DefaultClient, API: gh.URL, Auth: auth}
}

func files(manifest string) map[string]string {
	return map[string]string{"cubby.toml": manifest}
}

type staticToken string

func (s staticToken) Token(context.Context) (string, error) { return string(s), nil }

// memoryStore is safe to share, since a refresh can outlive its caller.
type memoryStore struct {
	mu    sync.Mutex
	token *github.Token
}

func (m *memoryStore) Load() (github.Token, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.token == nil {
		return github.Token{}, github.ErrNotSignedIn
	}
	return *m.token, nil
}

func (m *memoryStore) Save(t github.Token) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.token = &t
	return nil
}

func (m *memoryStore) Delete() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.token = nil
	return nil
}

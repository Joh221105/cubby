package github_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Joh221105/cubby/internal/github"
	"github.com/Joh221105/cubby/internal/github/githubtest"
	"github.com/Joh221105/cubby/internal/github/httpclient"
)

// expired is a saved sign-in that has to be refreshed before it's used.
func expired() github.Token {
	return github.Token{Access: "old", Refresh: "ghr_test", Expiry: time.Now().Add(-time.Hour),
		RefreshExpiry: time.Now().Add(time.Hour)}
}

func session(gh *githubtest.Server, store github.CredentialStore) *github.Session {
	return &github.Session{Flow: &github.DeviceFlow{ClientID: "Iv1.test", Web: gh.URL, HTTP: http.DefaultClient}, Store: store}
}

func TestATransientRefreshFailureKeepsTheSignIn(t *testing.T) {
	for name, fail := range map[string]func(*githubtest.Server){
		"offline": func(gh *githubtest.Server) { gh.Close() },
		"a server error": func(gh *githubtest.Server) {
			gh.TokenStatus, gh.TokenBody = http.StatusBadGateway, "<html>Unicorn!</html>"
		},
		"a captive portal":        func(gh *githubtest.Server) { gh.TokenBody = "<html>Accept the hotel's terms</html>" },
		"an empty answer":         func(gh *githubtest.Server) { gh.TokenBody = "{}" },
		"an unknown error":        func(gh *githubtest.Server) { gh.TokenError = "temporarily_unavailable" },
		"a wrong client ID":       func(gh *githubtest.Server) { gh.TokenError = "incorrect_client_credentials" },
		"a proxy's access denied": func(gh *githubtest.Server) { gh.TokenStatus, gh.TokenBody = http.StatusForbidden, "denied" },
	} {
		t.Run(name, func(t *testing.T) {
			gh := githubtest.New(t)
			fail(gh)
			store := &memoryStore{}
			s := session(gh, store)
			if err := s.SignIn(expired()); err != nil {
				t.Fatal(err)
			}
			token, err := s.Token(context.Background())
			if err == nil || errors.Is(err, github.ErrNotSignedIn) {
				t.Errorf("Token() = %q, %v; want an error other than ErrNotSignedIn", token, err)
			}
			if saved, err := store.Load(); err != nil || saved.Refresh != "ghr_test" {
				t.Errorf("after the failure the saved sign-in is %+v, %v; want it kept", saved, err)
			}
		})
	}
}

func TestATokenThatHasntExpiredYetIsUsedWhenRefreshingFails(t *testing.T) {
	gh := githubtest.New(t)
	gh.Close()
	s := session(gh, &memoryStore{})
	token := expired()
	token.Expiry = time.Now().Add(time.Minute) // within the refresh margin
	if err := s.SignIn(token); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Token(context.Background()); err != nil || got != "old" {
		t.Errorf("Token() = %q, %v; want the token that's still good", got, err)
	}
}

func TestARejectedRefreshTokenEndsTheSignIn(t *testing.T) {
	for _, code := range []string{"bad_refresh_token", "invalid_grant"} {
		for _, status := range []int{http.StatusOK, http.StatusBadRequest} {
			t.Run(fmt.Sprint(code, status), func(t *testing.T) {
				t.Parallel() // each waits a while for another process's token
				gh := githubtest.New(t)
				gh.TokenError, gh.TokenStatus = code, status
				s := session(gh, &memoryStore{})
				if err := s.SignIn(expired()); err != nil {
					t.Fatal(err)
				}
				_, err := s.Token(context.Background())
				if !errors.Is(err, github.ErrNotSignedIn) || s.SignedIn() {
					t.Errorf("Token() = %v (signed in: %v), want ErrNotSignedIn", err, s.SignedIn())
				}
			})
		}
	}
}

func TestSigningOutOrInDuringARefreshWins(t *testing.T) {
	gh := githubtest.New(t)
	store := &memoryStore{}
	s := session(gh, store)
	if err := s.SignIn(expired()); err != nil {
		t.Fatal(err)
	}
	gh.OnToken = func() { _ = s.SignOut() }
	if _, err := s.Token(context.Background()); !errors.Is(err, github.ErrNotSignedIn) || s.SignedIn() {
		t.Errorf("after signing out: Token() = %v (signed in: %v), want ErrNotSignedIn", err, s.SignedIn())
	}

	if err := s.SignIn(expired()); err != nil {
		t.Fatal(err)
	}
	gh.OnToken = func() { _ = s.SignIn(github.Token{Access: "someone else", Refresh: "ghr_else"}) }
	if token, err := s.Token(context.Background()); err != nil || token != "someone else" {
		t.Errorf("after signing in again: Token() = %q, %v; want the new sign-in's", token, err)
	}
	if saved, _ := store.Load(); saved.Refresh != "ghr_else" {
		t.Errorf("saved %+v, want the new sign-in", saved)
	}
}

// The keychain holds JSON, so each load builds its times anew.
func TestRefreshingASignInSavedAsJSON(t *testing.T) {
	gh := githubtest.New(t)
	store := &jsonStore{}
	s := session(gh, store)
	token := expired()
	token.Expiry = token.Expiry.In(time.FixedZone("", 5*60*60+30*60))
	if err := s.SignIn(token); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Token(context.Background()); err != nil || got != githubtest.Token {
		t.Errorf("Token() = %q, %v; want the refreshed token", got, err)
	}
	if saved, _ := store.Load(); saved.Refresh != "ghr_refreshed" {
		t.Errorf("saved %+v, want the refreshed token", saved)
	}
}

// Canceling whoever asked for a token mustn't abandon a refresh GitHub may
// already have answered: the old refresh token would be spent and the new
// one lost.
func TestCancelingDuringARefreshKeepsTheNewToken(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	gh := githubtest.New(t)
	gh.OnToken = func() { cancel() }
	store := &memoryStore{}
	s := session(gh, store)
	if err := s.SignIn(expired()); err != nil {
		t.Fatal(err)
	}
	_, _ = s.Token(ctx) // what it returns doesn't matter, only what's saved
	if saved, err := store.Load(); err != nil || saved.Refresh != "ghr_refreshed" {
		t.Errorf("saved %+v, %v; want the refreshed token", saved, err)
	}
}

// The desktop app and the CLI share one saved sign-in, and its refresh token
// works once.
func TestTwoProcessesRefreshingAtOnceBothStaySignedIn(t *testing.T) {
	gh := githubtest.New(t)
	gh.SingleUse = true
	store := &sharedStore{memoryStore: memoryStore{}, saveDelay: 100 * time.Millisecond}
	if err := store.Save(expired()); err != nil {
		t.Fatal(err)
	}
	// Both have loaded the old token before either refreshes.
	var loaded sync.WaitGroup
	loaded.Add(2)
	store.afterLoad = func() { loaded.Done(); loaded.Wait() }

	var wg sync.WaitGroup
	for range 2 {
		s := session(gh, store) // each process has a Session of its own
		wg.Go(func() {
			if token, err := s.Token(context.Background()); err != nil || token != githubtest.Token {
				t.Errorf("Token() = %q, %v; want %q", token, err, githubtest.Token)
			}
		})
	}
	wg.Wait()
	if saved, err := store.Load(); err != nil || saved.Refresh != "ghr_refreshed" {
		t.Errorf("saved %+v, %v; want the refreshed sign-in", saved, err)
	}
}

// Refreshing also retires the old access token, so a request from another
// process can be refused partway through. It's retried with the new one.
func TestARequestIsRetriedWhenAnotherProcessRefreshed(t *testing.T) {
	gh := githubtest.New(t)
	auth := &changingToken{tokens: []string{"retired", githubtest.Token}}
	if login, err := client(gh, auth).User(context.Background()); err != nil || login != "friend" {
		t.Errorf("User() = %q, %v; want it retried with the new token", login, err)
	}

	// The same token again wouldn't help.
	auth = &changingToken{tokens: []string{"revoked"}}
	if _, err := client(gh, auth).User(context.Background()); !errors.Is(err, github.ErrUnauthorized) || auth.calls > 2 {
		t.Errorf("User() with a revoked token = %v after %d tokens, want ErrUnauthorized", err, auth.calls)
	}
}

func TestDownloadsAreCapped(t *testing.T) {
	gh := githubtest.New(t)
	gh.Push("john/huge", false, "main", "aaaaaaa1", files(strings.Repeat("text that compresses badly: 8f3a", 100)))
	ref := github.Ref{Owner: "john", Repo: "huge"}
	c := client(gh, nil)
	c.MaxDownload = 100
	if _, err := c.Download(context.Background(), ref, "aaaaaaa1", filepath.Join(t.TempDir(), "src")); !errors.Is(err, httpclient.ErrTooLarge) {
		t.Errorf("Download() past the limit = %v, want ErrTooLarge", err)
	}
	c.MaxDownload = 0
	if _, err := c.Download(context.Background(), ref, "aaaaaaa1", filepath.Join(t.TempDir(), "src")); err != nil {
		t.Errorf("Download() within the default limit = %v", err)
	}
}

func TestClientsDontWaitForever(t *testing.T) {
	if c := github.NewClient(nil).HTTP; c == http.DefaultClient || c.Timeout != 0 {
		t.Error("NewClient needs timeouts for each wait, and none for a whole download")
	}
	if c := github.NewDeviceFlow("x").HTTP; c == http.DefaultClient {
		t.Error("NewDeviceFlow has no timeouts")
	}
}

func TestTheTokenStaysWithGitHubOnARedirect(t *testing.T) {
	var leaked string
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"login":"x"}`))
	}))
	t.Cleanup(elsewhere.Close)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL+r.URL.Path, http.StatusFound)
	}))
	t.Cleanup(api.Close)
	t.Setenv("CUBBY_GITHUB_API_URL", api.URL)

	if _, err := github.NewClient(staticToken("secret")).User(context.Background()); err != nil {
		t.Fatal(err)
	}
	if leaked != "" {
		t.Errorf("the redirect's target received %q", leaked)
	}
}

type jsonStore struct {
	data []byte
}

func (j *jsonStore) Load() (github.Token, error) {
	var t github.Token
	if j.data == nil {
		return t, github.ErrNotSignedIn
	}
	err := json.Unmarshal(j.data, &t)
	return t, err
}

func (j *jsonStore) Save(t github.Token) (err error) {
	j.data, err = json.Marshal(t)
	return err
}

func (j *jsonStore) Delete() error {
	j.data = nil
	return nil
}

// changingToken hands out each token in turn, then keeps to the last.
type changingToken struct {
	tokens []string
	calls  int
}

func (c *changingToken) Token(context.Context) (string, error) {
	i := min(c.calls, len(c.tokens)-1)
	c.calls++
	return c.tokens[i], nil
}

// sharedStore is a store two processes use at once, with a slow Save.
type sharedStore struct {
	mu sync.Mutex
	memoryStore
	saveDelay time.Duration
	loads     int
	afterLoad func() // for the first two loads
}

func (s *sharedStore) Load() (github.Token, error) {
	s.mu.Lock()
	t, err := s.memoryStore.Load()
	s.loads++
	wait := s.afterLoad != nil && s.loads <= 2
	s.mu.Unlock()
	if wait {
		s.afterLoad()
	}
	return t, err
}

func (s *sharedStore) Save(t github.Token) error {
	time.Sleep(s.saveDelay)
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.memoryStore.Save(t)
}

func (s *sharedStore) Delete() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.memoryStore.Delete()
}

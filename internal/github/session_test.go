package github_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Joh221105/cubby/internal/github"
	"github.com/Joh221105/cubby/internal/github/githubtest"
	"github.com/Joh221105/cubby/internal/httpclient"
	"github.com/Joh221105/cubby/internal/lock"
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
			token, err := s.Token(testContext(t))
			if !errors.Is(err, github.ErrCantRenew) || errors.Is(err, github.ErrNotSignedIn) {
				t.Errorf("Token() = %q, %v; want ErrCantRenew", token, err)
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
	if got, err := s.Token(testContext(t)); err != nil || got != "old" {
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
				_, err := s.Token(testContext(t))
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
	if _, err := s.Token(testContext(t)); !errors.Is(err, github.ErrNotSignedIn) || s.SignedIn() {
		t.Errorf("after signing out: Token() = %v (signed in: %v), want ErrNotSignedIn", err, s.SignedIn())
	}

	if err := s.SignIn(expired()); err != nil {
		t.Fatal(err)
	}
	gh.OnToken = func() { _ = s.SignIn(github.Token{Access: "someone else", Refresh: "ghr_else"}) }
	if token, err := s.Token(testContext(t)); err != nil || token != "someone else" {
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
	if got, err := s.Token(testContext(t)); err != nil || got != githubtest.Token {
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
	eventuallySaved(t, store, "ghr_refreshed")
}

func eventuallySaved(t *testing.T, store github.CredentialStore, refresh string) {
	t.Helper()
	var saved github.Token
	var err error
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if saved, err = store.Load(); err == nil && saved.Refresh == refresh {
			return
		}
	}
	t.Errorf("saved %+v, %v; want the refresh token %s", saved, err, refresh)
}

func testContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// Errors about Cubby itself rather than the sign-in, or that GitHub may take
// back, don't forget it, but retrying won't help either.
func TestAPermanentRefreshErrorKeepsTheSignInAndSaysWhatToDo(t *testing.T) {
	for _, code := range []string{"incorrect_client_credentials", "invalid_client", "unauthorized_client"} {
		for _, status := range []int{http.StatusOK, http.StatusBadRequest, http.StatusUnauthorized} {
			gh := githubtest.New(t)
			gh.TokenError, gh.TokenStatus = code, status
			s := session(gh, &memoryStore{})
			if err := s.SignIn(expired()); err != nil {
				t.Fatal(err)
			}
			_, err := s.Token(testContext(t))
			if !errors.Is(err, github.ErrSignInUnusable) || !strings.Contains(err.Error(), "sign out") || !s.SignedIn() {
				t.Errorf("%s with status %d: Token() = %v (signed in: %v), want ErrSignInUnusable", code, status, err, s.SignedIn())
			}
		}
	}

	// A build without a client ID can't renew anything.
	gh := githubtest.New(t)
	s := session(gh, &memoryStore{})
	s.Flow.ClientID = ""
	if err := s.SignIn(expired()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Token(testContext(t)); !errors.Is(err, github.ErrSignInUnusable) || !s.SignedIn() {
		t.Errorf("without a client ID: Token() = %v (signed in: %v), want ErrSignInUnusable", err, s.SignedIn())
	}
}

// Public repositories don't need a sign-in, so one that can't be renewed
// mustn't get in their way, or make private ones look lost.
func TestASignInThatCantBeRenewedStillReadsPublicRepositories(t *testing.T) {
	for name, c := range map[string]struct {
		fail func(auth *githubtest.Server)
		want error
	}{
		"permanent": {func(auth *githubtest.Server) { auth.TokenError = "incorrect_client_credentials" }, github.ErrSignInUnusable},
		"transient": {func(auth *githubtest.Server) { auth.Close() }, github.ErrCantRenew},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := testContext(t)
			gh, auth := githubtest.New(t), githubtest.New(t)
			gh.Push("john/public", false, "main", "aaaaaaa1", files("public")) // without a release
			gh.Push("john/private", true, "main", "bbbbbbb2", files("private"))
			c.fail(auth)
			s := session(auth, &memoryStore{})
			if err := s.SignIn(expired()); err != nil {
				t.Fatal(err)
			}
			api := client(gh, s)

			public, private := github.Ref{Owner: "john", Repo: "public"}, github.Ref{Owner: "john", Repo: "private"}
			got, err := api.Resolve(ctx, public)
			if err != nil || got.Ref != "main" || got.SHA != "aaaaaaa1" {
				t.Errorf("Resolve(public) = %+v, %v", got, err)
			}
			if _, err := api.Download(ctx, public, "aaaaaaa1", filepath.Join(t.TempDir(), "src")); err != nil {
				t.Errorf("Download(public) = %v", err)
			}
			public.Ref = "nope"
			if _, err := api.Resolve(ctx, public); !errors.Is(err, github.ErrNotFound) || errors.Is(err, c.want) {
				t.Errorf("Resolve(public@nope) = %v, want ErrNotFound", err)
			}

			_, resolveErr := api.Resolve(ctx, private)
			_, downloadErr := api.Download(ctx, private, "bbbbbbb2", filepath.Join(t.TempDir(), "src"))
			_, userErr := api.User(ctx)
			for what, err := range map[string]error{"Resolve(private)": resolveErr, "Download(private)": downloadErr, "User()": userErr} {
				if !errors.Is(err, c.want) || errors.Is(err, github.ErrNotFound) || errors.Is(err, github.ErrUnauthorized) {
					t.Errorf("%s = %v, want only %v", what, err, c.want)
				}
			}
			if !s.SignedIn() {
				t.Error("the sign-in was forgotten")
			}
		})
	}
}

// Canceling, or quitting, doesn't wait for a refresh, which finishes on its
// own. Everyone who needs a token meanwhile shares the one refresh.
func TestCallersDontWaitForARefreshTheyGaveUpOn(t *testing.T) {
	release := make(chan struct{})
	var requests atomic.Int64
	gh := githubtest.New(t)
	gh.OnToken = func() { requests.Add(1); <-release }
	store := &memoryStore{}
	s := session(gh, store)
	if err := s.SignIn(expired()); err != nil {
		t.Fatal(err)
	}

	patient := make(chan error, 1)
	go func() {
		token, err := s.Token(testContext(t))
		if err == nil && token != githubtest.Token {
			err = fmt.Errorf("token %q", token)
		}
		patient <- err
	}()
	// If callers do wait, the refresh is let go so that they finish late
	// rather than never.
	unstick := time.AfterFunc(3*time.Second, func() { close(release) })
	start := time.Now()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
			defer cancel()
			if _, err := s.Token(ctx); !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("Token() = %v, want context.DeadlineExceeded", err)
			}
		})
	}
	wg.Wait()
	if waited := time.Since(start); waited > 2*time.Second {
		t.Errorf("callers that gave up after 50ms waited %v", waited)
	}
	if unstick.Stop() {
		close(release)
	}
	if err := <-patient; err != nil {
		t.Errorf("the caller that waited: %v", err)
	}
	eventuallySaved(t, store, "ghr_refreshed")
	if n := requests.Load(); n != 1 {
		t.Errorf("%d refreshes, want 1 shared by all", n)
	}
}

// Checking many apps while GitHub can't be reached shouldn't wait on each.
func TestARecentRefreshFailureIsRemembered(t *testing.T) {
	var requests atomic.Int64
	gh := githubtest.New(t)
	gh.OnToken = func() { requests.Add(1) }
	gh.TokenStatus, gh.TokenBody = http.StatusBadGateway, "down"
	s := session(gh, &memoryStore{})
	s.RetryAfter = 300 * time.Millisecond
	if err := s.SignIn(expired()); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		if _, err := s.Token(testContext(t)); !errors.Is(err, github.ErrCantRenew) {
			t.Errorf("Token() = %v, want ErrCantRenew", err)
		}
	}
	if n := requests.Load(); n != 1 {
		t.Errorf("%d refreshes in a row, want 1", n)
	}

	// Another sign-in isn't held to it, and this one is tried again later.
	other := expired()
	other.Refresh = "ghr_other"
	if err := s.SignIn(other); err != nil {
		t.Fatal(err)
	}
	_, _ = s.Token(testContext(t))
	if n := requests.Load(); n != 2 {
		t.Errorf("%d refreshes after signing in again, want 2", n)
	}
	time.Sleep(2 * s.RetryAfter)
	_, _ = s.Token(testContext(t))
	if n := requests.Load(); n != 3 {
		t.Errorf("%d refreshes after a while, want 3", n)
	}
}

// Of two processes refreshing at once, the one GitHub turned down may give
// up on the sign-in before the other has its answer. That mustn't look like
// the user signing out.
func TestALateRefreshSurvivesAnotherProcessGivingUp(t *testing.T) {
	ctx := testContext(t)
	arrived, release := make(chan struct{}), make(chan struct{})
	var requests atomic.Int64
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) > 1 {
			_, _ = w.Write([]byte(`{"error":"bad_refresh_token"}`))
			return
		}
		close(arrived)
		<-release
		_, _ = w.Write([]byte(`{"access_token":"new","refresh_token":"ghr_new","expires_in":28800}`))
	}))
	t.Cleanup(slow.Close)
	store := &memoryStore{}
	if err := store.Save(expired()); err != nil {
		t.Fatal(err)
	}
	process := func() *github.Session {
		return &github.Session{Flow: &github.DeviceFlow{ClientID: "Iv1.test", Web: slow.URL, HTTP: http.DefaultClient}, Store: store}
	}
	winner, loser := process(), process()

	type result struct {
		token string
		err   error
	}
	won := make(chan result, 1)
	go func() {
		token, err := winner.Token(ctx)
		won <- result{token, err}
	}()
	<-arrived
	if _, err := loser.Token(ctx); !errors.Is(err, github.ErrNotSignedIn) || loser.SignedIn() {
		t.Errorf("the loser: Token() = %v (signed in: %v), want ErrNotSignedIn", err, loser.SignedIn())
	}
	before := requests.Load()
	if _, err := process().Token(ctx); !errors.Is(err, github.ErrNotSignedIn) || requests.Load() != before {
		t.Errorf("a third process: Token() = %v, asking GitHub %d more times; want ErrNotSignedIn without asking", err, requests.Load()-before)
	}
	close(release)
	if r := <-won; r.err != nil || r.token != "new" {
		t.Errorf("the winner: Token() = %q, %v; want the new token", r.token, r.err)
	}
	for name, s := range map[string]*github.Session{"winner": winner, "loser": loser} {
		if token, err := s.Token(ctx); err != nil || token != "new" || !s.SignedIn() {
			t.Errorf("the %s afterwards: Token() = %q, %v (signed in: %v); want the new token", name, token, err, s.SignedIn())
		}
	}
}

// slowSave signals when a save starts, and takes a while.
type slowSave struct {
	memoryStore
	started chan struct{}
}

func (s *slowSave) Save(t github.Token) error {
	s.started <- struct{}{}
	time.Sleep(200 * time.Millisecond)
	return s.memoryStore.Save(t)
}

func TestSigningOutWhileARefreshIsBeingSavedWins(t *testing.T) {
	gh := githubtest.New(t)
	store := &slowSave{started: make(chan struct{}, 1)}
	if err := store.memoryStore.Save(expired()); err != nil {
		t.Fatal(err)
	}
	s := session(gh, store)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = s.Token(testContext(t))
	}()
	<-store.started
	if err := s.SignOut(); err != nil {
		t.Fatal(err)
	}
	<-done
	if s.SignedIn() {
		t.Error("the refresh undid the sign-out")
	}
}

// lockedStore can be read, but not changed, while locked.
type lockedStore struct {
	memoryStore
	locked atomic.Bool
}

var errLocked = errors.New("the keychain is locked")

func (l *lockedStore) Save(t github.Token) error {
	if l.locked.Load() {
		return errLocked
	}
	return l.memoryStore.Save(t)
}

func (l *lockedStore) Delete() error {
	if l.locked.Load() {
		return errLocked
	}
	return l.memoryStore.Delete()
}

// GitHub has retired the old token by then, so the new one is all there is.
func TestARefreshThatCantBeSavedIsUsedByThisProcess(t *testing.T) {
	var requests atomic.Int64
	gh := githubtest.New(t)
	gh.OnToken = func() { requests.Add(1) }
	store := &lockedStore{}
	s := session(gh, store)
	if err := s.SignIn(expired()); err != nil {
		t.Fatal(err)
	}
	store.locked.Store(true)
	for range 2 {
		if token, err := s.Token(testContext(t)); err != nil || token != githubtest.Token || !s.SignedIn() {
			t.Errorf("Token() = %q, %v (signed in: %v); want the new token", token, err, s.SignedIn())
		}
	}
	if n := requests.Load(); n != 1 {
		t.Errorf("%d refreshes, want 1", n)
	}

	// It doesn't outlast the sign-in, even when another process signs out.
	if err := store.memoryStore.Delete(); err != nil {
		t.Fatal(err)
	}
	if token, err := s.Token(testContext(t)); !errors.Is(err, github.ErrNotSignedIn) {
		t.Errorf("after signing out elsewhere: Token() = %q, %v; want ErrNotSignedIn", token, err)
	}
}

// A sign-in that's over is over for this process even if the store can't be
// changed to say so, and GitHub isn't asked about it again.
func TestASignInThatIsOverWhenTheStoreCantBeChanged(t *testing.T) {
	gone := expired()
	gone.RefreshExpiry = time.Now().Add(-time.Minute)
	for name, c := range map[string]struct {
		token   github.Token
		refused int64 // how many refreshes GitHub is asked for
	}{
		"rejected": {expired(), 1},
		"expired":  {gone, 0},
	} {
		t.Run(name, func(t *testing.T) {
			var requests atomic.Int64
			gh := githubtest.New(t)
			gh.TokenError = "bad_refresh_token"
			gh.OnToken = func() { requests.Add(1) }
			store := &lockedStore{}
			s := session(gh, store)
			if err := s.SignIn(c.token); err != nil {
				t.Fatal(err)
			}
			store.locked.Store(true)
			start := time.Now()
			for range 4 {
				if _, err := s.Token(testContext(t)); !errors.Is(err, github.ErrNotSignedIn) || s.SignedIn() {
					t.Errorf("Token() = %v (signed in: %v), want ErrNotSignedIn", err, s.SignedIn())
				}
			}
			if n := requests.Load(); n != c.refused {
				t.Errorf("%d refreshes, want %d", n, c.refused)
			}
			if took := time.Since(start); took > 3*time.Second {
				t.Errorf("took %v, so each call waited for another process", took)
			}

			// Signing in again works once the store does.
			store.locked.Store(false)
			fresh := c.token
			fresh.Expiry = time.Now().Add(time.Hour)
			if err := s.SignIn(fresh); err != nil {
				t.Fatal(err)
			}
			if token, err := s.Token(testContext(t)); err != nil || token != fresh.Access || !s.SignedIn() {
				t.Errorf("after signing in: Token() = %q, %v (signed in: %v)", token, err, s.SignedIn())
			}
		})
	}
}

// exitingTransport ends the goroutine using it, as a panic would unwind it.
type exitingTransport struct{}

func (exitingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	runtime.Goexit()
	return nil, nil
}

func TestARefreshThatDiesDoesntHangItsCallers(t *testing.T) {
	gh := githubtest.New(t)
	s := session(gh, &memoryStore{})
	if err := s.SignIn(expired()); err != nil {
		t.Fatal(err)
	}
	s.Flow.HTTP = &http.Client{Transport: exitingTransport{}}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if token, err := s.Token(ctx); !errors.Is(err, github.ErrCantRenew) {
		t.Errorf("Token() = %q, %v; want ErrCantRenew", token, err)
	}
	s.Flow.HTTP = http.DefaultClient
	if token, err := s.Token(testContext(t)); err != nil || token != githubtest.Token {
		t.Errorf("the next Token() = %q, %v; want a refreshed token", token, err)
	}
}

func TestOnlyBeingOfflineIsBlamedOnTheConnection(t *testing.T) {
	for _, offline := range []bool{true, false} {
		gh := githubtest.New(t)
		if gh.TokenError = "surprise"; offline {
			gh.Close()
		}
		s := session(gh, &memoryStore{})
		if err := s.SignIn(expired()); err != nil {
			t.Fatal(err)
		}
		_, err := s.Token(testContext(t))
		if !errors.Is(err, github.ErrCantRenew) || strings.Contains(err.Error(), "internet connection") != offline {
			t.Errorf("offline = %v: Token() = %v", offline, err)
		}
	}
}

// The desktop app and the CLI share one saved sign-in, and its refresh token
// works once.
func TestTwoProcessesRefreshingAtOnceBothStaySignedIn(t *testing.T) {
	gh := githubtest.New(t)
	gh.SingleUse = true
	store := &sharedStore{saveDelay: 100 * time.Millisecond}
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
			if token, err := s.Token(testContext(t)); err != nil || token != githubtest.Token {
				t.Errorf("Token() = %q, %v; want %q", token, err, githubtest.Token)
			}
		})
	}
	wg.Wait()
	if saved, err := store.Load(); err != nil || saved.Refresh != "ghr_refreshed" {
		t.Errorf("saved %+v, %v; want the refreshed sign-in", saved, err)
	}
}

// beforeSave is one process's view of a store. The first time it has decided
// to save something, it first lets another process do something too, for as
// long as that takes but no more than a while, in case it's made to wait.
type beforeSave struct {
	github.CredentialStore
	once  sync.Once
	other func()
}

func (b *beforeSave) Save(t github.Token) error {
	b.once.Do(func() {
		done := make(chan struct{})
		go func() { defer close(done); b.other() }()
		select {
		case <-done:
		case <-time.After(500 * time.Millisecond):
		}
	})
	return b.CredentialStore.Save(t)
}

// A process that gives up on the sign-in at the moment another saves a new
// token mustn't put the old one back.
func TestGivingUpDoesntUndoAnotherProcesssRefresh(t *testing.T) {
	ctx := testContext(t)
	arrived, release := make(chan struct{}), make(chan struct{})
	var requests atomic.Int64
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) > 1 {
			_, _ = w.Write([]byte(`{"error":"bad_refresh_token"}`))
			return
		}
		close(arrived)
		<-release
		_, _ = w.Write([]byte(`{"access_token":"new","refresh_token":"ghr_new","expires_in":28800}`))
	}))
	t.Cleanup(gh.Close)
	shared, path := &memoryStore{}, filepath.Join(t.TempDir(), "github.lock")
	if err := shared.Save(expired()); err != nil {
		t.Fatal(err)
	}
	process := func(store github.CredentialStore) *github.Session {
		return &github.Session{Flow: &github.DeviceFlow{ClientID: "Iv1.test", Web: gh.URL, HTTP: http.DefaultClient}, Store: store, Lock: path}
	}
	winner := process(shared)
	won := make(chan error, 1)
	go func() { _, err := winner.Token(ctx); won <- err }()
	<-arrived
	finished := make(chan struct{})
	loser := process(&beforeSave{CredentialStore: shared, other: func() {
		close(release)
		if err := <-won; err != nil {
			t.Errorf("the winner: Token() = %v", err)
		}
		close(finished)
	}})
	_, _ = loser.Token(ctx) // it may well give up
	<-finished
	for name, s := range map[string]*github.Session{"winner": winner, "loser": loser} {
		if token, err := s.Token(ctx); err != nil || token != "new" {
			t.Errorf("the %s afterwards: Token() = %q, %v; want the new token", name, token, err)
		}
	}
}

// Nor can a refresh undo another process's sign-out or sign-in.
func TestSigningOutOrInElsewhereWhileARefreshIsBeingSavedWins(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*github.Session) error
		want   string
	}{
		"out": {(*github.Session).SignOut, ""},
		"in":  {func(s *github.Session) error { return s.SignIn(github.Token{Access: "else", Refresh: "ghr_else"}) }, "else"},
	} {
		t.Run(name, func(t *testing.T) {
			shared, path := &memoryStore{}, filepath.Join(t.TempDir(), "github.lock")
			if err := shared.Save(expired()); err != nil {
				t.Fatal(err)
			}
			gh := githubtest.New(t)
			elsewhere := session(gh, shared)
			elsewhere.Lock = path
			finished := make(chan struct{})
			s := session(gh, &beforeSave{CredentialStore: shared, other: func() {
				if err := c.change(elsewhere); err != nil {
					t.Error(err)
				}
				close(finished)
			}})
			s.Lock = path
			_, _ = s.Token(testContext(t))
			<-finished
			if saved, err := shared.Load(); saved.Access != c.want || (err != nil) != (c.want == "") {
				t.Errorf("saved %+v, %v; want %q", saved, err, c.want)
			}
		})
	}
}

// Another process can be stuck holding the lock, such as while the keychain
// asks its user something, and there may be no lock at all.
func TestALockThatCantBeHadDoesntStopSigningInOrOut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "github.lock")
	held, err := lock.Acquire(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Release() })
	for name, path := range map[string]string{"stuck": path, "none": t.TempDir()} {
		gh := githubtest.New(t)
		s := session(gh, &memoryStore{})
		s.Lock = path
		start := time.Now()
		if err := s.SignIn(expired()); err != nil {
			t.Errorf("%s: SignIn() = %v", name, err)
		}
		if token, err := s.Token(testContext(t)); err != nil || token != githubtest.Token {
			t.Errorf("%s: Token() = %q, %v; want the refreshed token", name, token, err)
		}
		if err := s.SignOut(); err != nil || s.SignedIn() {
			t.Errorf("%s: SignOut() = %v (signed in: %v)", name, err, s.SignedIn())
		}
		if took := time.Since(start); took > 5*time.Second {
			t.Errorf("%s: took %v", name, took)
		}
	}
}

// Refreshing also retires the old access token, so a request from another
// process can be refused partway through. It's retried with the new one.
func TestARequestIsRetriedWhenAnotherProcessRefreshed(t *testing.T) {
	gh := githubtest.New(t)
	auth := &changingToken{tokens: []string{"retired", githubtest.Token}}
	if login, err := client(gh, auth).User(testContext(t)); err != nil || login != "friend" {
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

	if _, err := github.NewClient(staticToken("secret")).User(testContext(t)); err != nil {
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

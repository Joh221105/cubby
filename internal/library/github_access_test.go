package library

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Joh221105/cubby/internal/github"
	"github.com/Joh221105/cubby/internal/github/githubtest"
)

// privateTextbook installs the textbook from a private repository, through a
// session whose token is about to need refreshing at auth.
func privateTextbook(t *testing.T) (lib *Library, gh, auth *githubtest.Server, session *github.Session) {
	t.Helper()
	ctx := context.Background()
	gh, auth = githubtest.New(t), githubtest.New(t)
	gh.Push("john/textbook", true, "main", "aaaaaaa1", textbookFiles(textbookManifest))
	lib, _ = openLibrary(t)
	session = &github.Session{
		Flow:  &github.DeviceFlow{ClientID: "Iv1.test", Web: auth.URL, HTTP: http.DefaultClient},
		Store: &memoryStore{},
		// Tests don't wait to try again.
		RetryAfter: time.Nanosecond,
	}
	lib.UseGitHub(&github.Client{HTTP: http.DefaultClient, API: gh.URL, Auth: session}, session.SignedIn)
	signIn(t, session, time.Hour)
	review, _, err := lib.PrepareGitHub(ctx, "john/textbook")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Install(ctx, review.ID); err != nil {
		t.Fatal(err)
	}
	return lib, gh, auth, session
}

func signIn(t *testing.T, s *github.Session, expiresIn time.Duration) {
	t.Helper()
	if err := s.SignIn(github.Token{Access: githubtest.Token, Refresh: "ghr_test", Expiry: time.Now().Add(expiresIn),
		RefreshExpiry: time.Now().Add(24 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
}

func accessLost(t *testing.T, lib *Library) bool {
	t.Helper()
	app, err := lib.App(context.Background(), "dev.john.textbook")
	if err != nil {
		t.Fatal(err)
	}
	return app.AccessLost
}

// A sign-in that can't be renewed right now says nothing about access, and
// isn't given up.
func TestFailingToRenewTheSignInDoesntLoseAccess(t *testing.T) {
	ctx := context.Background()
	lib, gh, auth, session := privateTextbook(t)
	signIn(t, session, -time.Hour)
	auth.TokenStatus, auth.TokenBody = http.StatusServiceUnavailable, "down"

	if err := lib.CheckUpdates(ctx); err == nil || errors.Is(err, ErrNeedsSignIn) {
		t.Errorf("CheckUpdates() while sign-ins can't be renewed = %v, want that error", err)
	}
	if accessLost(t, lib) {
		t.Error("the app shows access as lost because the sign-in couldn't be renewed")
	}
	if !session.SignedIn() {
		t.Error("the sign-in was forgotten")
	}

	// Once GitHub is back, the same sign-in finds out about a new commit.
	auth.TokenStatus, auth.TokenBody = 0, ""
	gh.Push("john/textbook", true, "main", "bbbbbbb2", textbookFiles(textbookManifest))
	if err := lib.CheckUpdates(ctx); err != nil {
		t.Fatal(err)
	}
	if app, _ := lib.App(ctx, "dev.john.textbook"); app.Update == nil || app.AccessLost {
		t.Errorf("after GitHub came back: update = %+v, access lost = %v", app.Update, app.AccessLost)
	}
}

// With a sign-in that won't ever renew, public apps still get updates, and
// private ones say what to do.
func TestAnUnusableSignInDoesntStopPublicUpdates(t *testing.T) {
	ctx := context.Background()
	lib, gh, auth, session := privateTextbook(t)
	gh.Push("john/guide", false, "main", "aaaaaaa1",
		textbookFiles(strings.Replace(textbookManifest, "dev.john.textbook", "dev.john.guide", 1)))
	review, _, err := lib.PrepareGitHub(ctx, "john/guide")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Install(ctx, review.ID); err != nil {
		t.Fatal(err)
	}
	gh.Push("john/guide", false, "main", "ccccccc3", textbookFiles(textbookManifest))

	signIn(t, session, -time.Hour)
	auth.TokenError = "incorrect_client_credentials"
	if err := lib.CheckUpdates(ctx); !errors.Is(err, github.ErrSignInUnusable) {
		t.Errorf("CheckUpdates() = %v, want ErrSignInUnusable for the private app", err)
	}
	if accessLost(t, lib) || !session.SignedIn() {
		t.Errorf("access lost = %v, signed in = %v", accessLost(t, lib), session.SignedIn())
	}
	if app, _ := lib.App(ctx, "dev.john.guide"); app.Update == nil || app.AccessLost {
		t.Errorf("the public app: update = %+v, access lost = %v; want the update", app.Update, app.AccessLost)
	}
	if _, _, err := lib.PrepareGitHub(ctx, "john/textbook"); !errors.Is(err, github.ErrSignInUnusable) || errors.Is(err, ErrNoAccess) {
		t.Errorf("PrepareGitHub(private) = %v, want ErrSignInUnusable", err)
	}
}

// Signed out, GitHub hides every private repository, so its "not found"
// doesn't mean the owner took access away.
func TestSignedOutIsNotAccessLost(t *testing.T) {
	ctx := context.Background()
	lib, gh, auth, session := privateTextbook(t)
	signIn(t, session, -time.Hour)
	auth.TokenError = "bad_refresh_token" // ends the sign-in
	if err := lib.CheckUpdates(ctx); !errors.Is(err, ErrNeedsSignIn) {
		t.Errorf("CheckUpdates() once the sign-in ended = %v, want ErrNeedsSignIn", err)
	}
	if session.SignedIn() || accessLost(t, lib) {
		t.Errorf("signed in = %v, access lost = %v; want neither", session.SignedIn(), accessLost(t, lib))
	}

	// Signed in again, losing access shows, and signing out doesn't hide it.
	signIn(t, session, time.Hour)
	gh.Revoke("john/textbook")
	if err := lib.CheckUpdates(ctx); err != nil || !accessLost(t, lib) {
		t.Errorf("after access was revoked: %v, access lost = %v", err, accessLost(t, lib))
	}
	if err := session.SignOut(); err != nil {
		t.Fatal(err)
	}
	if err := lib.CheckUpdates(ctx); !errors.Is(err, ErrNeedsSignIn) || !accessLost(t, lib) {
		t.Errorf("after signing out too: %v, access lost = %v", err, accessLost(t, lib))
	}
}

// Not being able to record that the sign-in ended doesn't change what it
// means.
func TestASignInThatEndsWithTheKeychainLockedIsNotAccessLost(t *testing.T) {
	for name, gone := range map[string]bool{"rejected": false, "expired": true} {
		t.Run(name, func(t *testing.T) {
			lib, _, auth, session := privateTextbook(t)
			auth.TokenError = "bad_refresh_token"
			token := github.Token{Access: githubtest.Token, Refresh: "ghr_test", Expiry: time.Now().Add(-time.Hour)}
			if gone {
				token.RefreshExpiry = time.Now().Add(-time.Minute)
			}
			if err := session.SignIn(token); err != nil {
				t.Fatal(err)
			}
			session.Store = readOnly{session.Store}
			if err := lib.CheckUpdates(context.Background()); !errors.Is(err, ErrNeedsSignIn) || accessLost(t, lib) {
				t.Errorf("CheckUpdates() = %v, access lost = %v; want ErrNeedsSignIn", err, accessLost(t, lib))
			}
		})
	}
}

type readOnly struct{ github.CredentialStore }

func (readOnly) Save(github.Token) error { return errors.New("the keychain is locked") }
func (readOnly) Delete() error           { return errors.New("the keychain is locked") }

// A public repository that's gone is gone for everyone, signed in or not.
func TestAPublicRepositoryThatDisappearsIsLost(t *testing.T) {
	ctx := context.Background()
	gh, empty := githubtest.New(t), githubtest.New(t)
	gh.Push("john/textbook", false, "main", "aaaaaaa1", textbookFiles(textbookManifest))
	lib, _ := openLibrary(t)
	withGitHub(lib, gh, false)
	review, _, err := lib.PrepareGitHub(ctx, "john/textbook")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Install(ctx, review.ID); err != nil {
		t.Fatal(err)
	}
	withGitHub(lib, empty, false)
	if err := lib.CheckUpdates(ctx); err != nil || !accessLost(t, lib) {
		t.Errorf("CheckUpdates() = %v, access lost = %v; want it lost", err, accessLost(t, lib))
	}
}

// Asking the OS keychain whether someone is signed in can wait on the user,
// and mustn't hold up everything else.
func TestExplainingDoesntHoldTheLibraryWhileAskingTheKeychain(t *testing.T) {
	ctx := context.Background()
	gh := githubtest.New(t)
	lib, _ := openLibrary(t)
	asked := false
	lib.UseGitHub(&github.Client{HTTP: http.DefaultClient, API: gh.URL}, func() bool {
		asked = true
		if !lib.mu.TryLock() {
			t.Error("the library is locked")
			return false
		}
		lib.mu.Unlock()
		return false
	})
	if _, _, err := lib.PrepareGitHub(ctx, "john/missing"); !errors.Is(err, ErrNeedsSignIn) || !asked {
		t.Errorf("PrepareGitHub() = %v, asked = %v", err, asked)
	}
}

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

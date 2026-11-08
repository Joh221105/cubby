package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Joh221105/cubby/internal/github"
	"github.com/Joh221105/cubby/internal/library"
)

// installLinkEvent tells the UI a cubby://install link was opened.
const installLinkEvent = "github:install-link"

// updateCheckEvery is how often Cubby asks GitHub about updates while open.
const updateCheckEvery = 6 * time.Hour

func init() {
	application.RegisterEvent[string](installLinkEvent)
}

// GitHubService signs in to GitHub and installs apps from it. Every install
// and update goes through a review the user accepts in the UI.
type GitHubService struct {
	library *LibraryService
	session *github.Session
	client  *github.Client
	stop    context.CancelFunc // ends the update checks
	window  *application.WebviewWindow

	mu          sync.Mutex
	login       string             // the signed-in account, once known
	pendingCode github.DeviceCode  // the sign-in code being entered
	cancelWait  context.CancelFunc // cancels waiting for it
	link        string             // an install link the UI hasn't taken yet
}

// Account is the GitHub sign-in as the UI shows it.
type Account struct {
	// Available is false in builds without a GitHub App client ID, which
	// can still install public apps.
	Available bool   `json:"available"`
	SignedIn  bool   `json:"signedIn"`
	Login     string `json:"login"`
}

// SignInCode is what the user enters on GitHub to sign in.
type SignInCode struct {
	UserCode        string `json:"userCode"`
	VerificationURI string `json:"verificationUri"`
	ExpiresIn       int    `json:"expiresIn"` // seconds
}

// ReviewResult is a review ready to accept, or why there isn't one. Errors
// come back here rather than as exceptions so the UI can act on them.
type ReviewResult struct {
	Review      *library.Review      `json:"review,omitempty"`
	Import      library.ImportResult `json:"import"`
	Error       string               `json:"error"`
	NeedsSignIn bool                 `json:"needsSignIn"` // signing in might help
	UpToDate    bool                 `json:"upToDate"`
}

// ServiceStartup connects the library to GitHub and starts checking for
// updates. It runs after LibraryService's, which opens the library.
//
//nolint:unparam // the signature is Wails's service interface
func (g *GitHubService) ServiceStartup(context.Context, application.ServiceOptions) error {
	g.session = github.DefaultSession()
	g.client = github.NewClient(g.session)
	g.library.lib.UseGitHub(g.client, g.session.SignedIn)

	ctx, stop := context.WithCancel(context.Background())
	g.stop = stop
	go g.checkForUpdates(ctx)
	return nil
}

// ServiceShutdown stops the update checks and any sign-in in progress.
//
//nolint:unparam // the signature is Wails's service interface
func (g *GitHubService) ServiceShutdown() error {
	if g.stop != nil {
		g.stop()
	}
	g.CancelSignIn()
	return nil
}

// checkForUpdates checks shortly after Cubby opens, then periodically.
// Failures (offline, rate limited) just wait for the next check.
func (g *GitHubService) checkForUpdates(ctx context.Context) {
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			_ = g.library.lib.CheckUpdates(ctx) // shown on the app pages; errors retry next time
			timer.Reset(updateCheckEvery)
		}
	}
}

// Account returns who is signed in.
func (g *GitHubService) Account(ctx context.Context) Account {
	a := Account{Available: github.ConfiguredClientID() != "", SignedIn: g.session.SignedIn()}
	if !a.SignedIn {
		return a
	}
	g.mu.Lock()
	a.Login = g.login
	g.mu.Unlock()
	if a.Login == "" {
		if login, err := g.client.User(ctx); err == nil {
			g.mu.Lock()
			g.login, a.Login = login, login
			g.mu.Unlock()
		}
	}
	return a
}

// StartSignIn asks GitHub for a code for the user to enter. FinishSignIn
// then waits for them to enter it.
func (g *GitHubService) StartSignIn(ctx context.Context) (SignInCode, error) {
	code, err := g.session.Flow.Start(ctx)
	if err != nil {
		return SignInCode{}, err
	}
	g.mu.Lock()
	g.pendingCode = code
	g.mu.Unlock()
	return SignInCode{UserCode: code.UserCode, VerificationURI: code.VerificationURI, ExpiresIn: code.ExpiresIn}, nil
}

// FinishSignIn waits until the user enters the code from StartSignIn on
// GitHub, then saves the sign-in to the keychain.
func (g *GitHubService) FinishSignIn() (Account, error) {
	ctx, cancel := context.WithCancel(context.Background())
	g.mu.Lock()
	if g.cancelWait != nil {
		g.cancelWait()
	}
	g.cancelWait = cancel
	code := g.pendingCode
	g.mu.Unlock()
	defer cancel()

	token, err := g.session.Flow.Wait(ctx, code)
	if err != nil {
		return Account{}, err
	}
	if err := g.session.SignIn(token); err != nil {
		return Account{}, err
	}
	g.mu.Lock()
	g.login = ""
	g.mu.Unlock()
	go func() { _ = g.library.lib.CheckUpdates(context.Background()) }() // access may have changed
	return g.Account(ctx), nil
}

// CancelSignIn stops waiting for a sign-in.
func (g *GitHubService) CancelSignIn() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.cancelWait != nil {
		g.cancelWait()
		g.cancelWait = nil
	}
}

// SignOut forgets the GitHub sign-in. Installed apps keep working.
func (g *GitHubService) SignOut() error {
	g.mu.Lock()
	g.login = ""
	g.mu.Unlock()
	return g.session.SignOut()
}

// Prepare downloads an app from GitHub and returns what it will run. Nothing
// runs until Install is called with the review's ID.
func (g *GitHubService) Prepare(ctx context.Context, ref string) ReviewResult {
	review, result, err := g.library.lib.PrepareGitHub(ctx, strings.TrimSpace(ref))
	return reviewResult(review, result, err)
}

// PrepareUpdate is Prepare for the newest commit of an installed app.
func (g *GitHubService) PrepareUpdate(ctx context.Context, appID string) ReviewResult {
	review, result, err := g.library.lib.PrepareUpdate(ctx, appID)
	return reviewResult(review, result, err)
}

func reviewResult(review library.Review, result library.ImportResult, err error) ReviewResult {
	if err != nil {
		return ReviewResult{Import: result, Error: err.Error(),
			NeedsSignIn: errors.Is(err, library.ErrNeedsSignIn), UpToDate: errors.Is(err, library.ErrUpToDate)}
	}
	return ReviewResult{Review: &review, Import: result}
}

// Install installs an app the user reviewed and accepted.
func (g *GitHubService) Install(ctx context.Context, reviewID string) AddAppResult {
	result, err := g.library.lib.Install(ctx, reviewID)
	out := AddAppResult{Import: result}
	if err != nil {
		out.Error = err.Error()
	}
	return out
}

// Discard deletes a review the user declined.
func (g *GitHubService) Discard(reviewID string) error {
	return g.library.lib.Discard(reviewID)
}

// CheckForUpdates asks GitHub about updates now.
func (g *GitHubService) CheckForUpdates(ctx context.Context) error {
	return g.library.lib.CheckUpdates(ctx)
}

// TakeInstallLink returns the install link Cubby was opened with, once, so a
// link that arrives before the UI loads isn't lost.
func (g *GitHubService) TakeInstallLink() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	link := g.link
	g.link = ""
	return link
}

// openInstallLink shows the review for a cubby://install link, opened by the
// OS or passed to a second copy of Cubby.
func (g *GitHubService) openInstallLink(link string) {
	ref, err := github.ParseInstallLink(link)
	if err != nil {
		return // not an install link; nothing to show
	}
	g.mu.Lock()
	g.link = ref.String()
	g.mu.Unlock()
	application.Get().Event.Emit(installLinkEvent, ref.String())
	if g.window != nil {
		g.window.Show()
		g.window.Focus()
	}
}

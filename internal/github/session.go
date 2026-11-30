package github

import (
	"cmp"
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
	// RetryAfter is how long a failed refresh is remembered instead of tried
	// again, so that checking many apps while GitHub can't be reached
	// doesn't wait for each; 0 means a few seconds.
	RetryAfter time.Duration

	// mu guards the fields below and makes checking the store and then
	// changing it one step. It's never held while talking to GitHub.
	mu     sync.Mutex
	flight *refresh // the refresh in progress, if any; a refresh token works only once
	failed struct {
		token Token
		err   error
		at    time.Time
	}
	// unsaved is a token that couldn't be saved over replaced, which GitHub
	// has retired. It's used, and saving it retried, while replaced is still
	// what's saved.
	unsaved  *Token
	replaced Token
}

// refresh is one refresh, shared by everyone who needs a token meanwhile.
// token and err are set once done is closed.
type refresh struct {
	done  chan struct{}
	token string
	err   error
}

// Errors from a sign-in that couldn't be renewed, but isn't over.
var (
	// ErrCantRenew means trying again later can work.
	ErrCantRenew = errors.New("couldn't renew your GitHub sign-in; check your internet connection and try again")
	// ErrSignInUnusable means trying again won't help.
	ErrSignInUnusable = errors.New("Cubby can't renew your GitHub sign-in; sign out of GitHub, then sign in again") //nolint:staticcheck // starts with a name
)

const (
	// refreshMargin renews tokens this long before they expire, so a request
	// never starts with a token that runs out partway.
	refreshMargin = 2 * time.Minute
	// refreshTimeout bounds a refresh, which keeps going when its callers
	// give up.
	refreshTimeout    = 30 * time.Second
	defaultRetryAfter = 5 * time.Second
	// After GitHub rejects a refresh token, how long and how often to look
	// for the sign-in of another process that used it first.
	settleTime     = 1500 * time.Millisecond
	settleInterval = 100 * time.Millisecond
)

// Token returns a current access token, refreshing and saving it if it's
// about to expire. It returns ErrNotSignedIn when no one is signed in or
// GitHub no longer accepts the sign-in, and ErrCantRenew or
// ErrSignInUnusable when the sign-in is kept but can't be used now. A caller
// that gives up returns at once; the refresh finishes without it.
func (s *Session) Token(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	s.mu.Lock()
	t, err := s.load()
	if err != nil || !t.needsRefresh() {
		s.mu.Unlock()
		return t.Access, err
	}
	f := s.flight
	if f == nil {
		f = &refresh{done: make(chan struct{})}
		s.flight = f
		// Once GitHub has answered, the old refresh token is spent, so this
		// mustn't stop with its caller.
		go s.run(context.WithoutCancel(ctx), f)
	}
	s.mu.Unlock()

	select {
	case <-f.done:
		return f.token, f.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (s *Session) run(ctx context.Context, f *refresh) {
	ctx, cancel := context.WithTimeout(ctx, refreshTimeout)
	defer cancel()
	f.token, f.err = s.refresh(ctx)
	s.mu.Lock()
	s.flight = nil
	s.mu.Unlock()
	close(f.done)
}

// refresh renews the saved token. Only one runs at a time.
func (s *Session) refresh(ctx context.Context) (string, error) {
	t, err := s.startRefresh()
	if err != nil || !t.needsRefresh() {
		return t.Access, err
	}
	if err := s.recentFailure(t); err != nil {
		return t.orElse(err)
	}
	fresh, err := s.Flow.Refresh(ctx, t.Refresh)
	if err == nil {
		return s.keep(t, fresh)
	}
	if errors.Is(err, ErrRefreshRejected) {
		return s.afterRejection(t, err)
	}
	if !errors.Is(err, ErrSignInUnusable) {
		err = fmt.Errorf("%w (%w)", ErrCantRenew, err)
	}
	s.mu.Lock()
	s.failed.token, s.failed.err, s.failed.at = t, err, time.Now()
	s.mu.Unlock()
	return t.orElse(err)
}

// startRefresh returns the token to refresh, or the answer if there's no
// need to ask GitHub: a token that's current, or an error.
func (s *Session) startRefresh() (Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.load()
	switch {
	case err != nil || !t.needsRefresh():
		return t, err
	case !t.refreshable():
		s.unsaved = nil
		return Token{}, errors.Join(ErrNotSignedIn, s.Store.Delete())
	}
	return t, nil
}

// recentFailure is why refreshing t failed a moment ago, if it did.
func (s *Session) recentFailure(t Token) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failed.token.same(t) && time.Since(s.failed.at) < cmp.Or(s.RetryAfter, defaultRetryAfter) {
		return s.failed.err
	}
	return nil
}

// keep saves the token that replaces old and returns it for use, unless the
// user signed out, or in as someone else, during the refresh.
func (s *Session) keep(old, fresh Token) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	saved, err := s.current()
	switch {
	case errors.Is(err, ErrNotSignedIn):
		return "", err
	case err == nil && !saved.same(old):
		return saved.orElse(ErrCantRenew)
	}
	if s.unsaved == nil {
		s.replaced = old
	}
	s.unsaved = &fresh // until it's saved; GitHub has already retired the old one
	if s.Store.Save(fresh) == nil {
		s.unsaved = nil
	}
	return fresh.Access, nil
}

// afterRejection decides whether a rejected refresh token ends the sign-in.
// The desktop app and the CLI share the saved sign-in, and a refresh token
// works once, so the usual reason is that the other one just used it and is
// about to save the token it got.
func (s *Session) afterRejection(rejected Token, cause error) (string, error) {
	for deadline := time.Now().Add(settleTime); ; time.Sleep(settleInterval) {
		token, done, err := s.settle(rejected, cause, time.Now().After(deadline))
		if done {
			return token, err
		}
	}
}

// settle looks once for another process's token, giving up on the sign-in
// if this is the last look.
func (s *Session) settle(rejected Token, cause error, last bool) (token string, done bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	saved, err := s.current()
	switch {
	case err != nil: // signed out meanwhile, or the store can't be read
		return "", true, err
	case !saved.same(rejected):
		token, err = saved.orElse(ErrCantRenew)
		return token, true, err
	case !last:
		return "", false, nil
	}
	// Not deleted: the other process may still be waiting for GitHub's
	// answer, and has to tell this from the user signing out.
	saved.Rejected = true
	s.unsaved = nil
	return "", true, errors.Join(ErrNotSignedIn, cause, s.Store.Save(saved))
}

// current returns the token in use, even a rejected one. mu must be held.
func (s *Session) current() (Token, error) {
	t, err := s.Store.Load()
	if errors.Is(err, ErrNotSignedIn) || (err == nil && s.unsaved != nil && !t.same(s.replaced)) {
		s.unsaved = nil // signed out, or in again, elsewhere
	}
	if err != nil || s.unsaved == nil {
		return t, err
	}
	fresh := *s.unsaved
	if s.Store.Save(fresh) == nil {
		s.unsaved = nil
	}
	return fresh, nil
}

// load is current without rejected tokens. mu must be held.
func (s *Session) load() (Token, error) {
	t, err := s.current()
	if err == nil && t.Rejected {
		err = ErrNotSignedIn
	}
	if err != nil {
		return Token{}, err
	}
	return t, nil
}

// same reports whether t and u are the same sign-in. Their times can differ
// in how they're represented, so they aren't compared.
func (t Token) same(u Token) bool {
	return t.Access == u.Access && t.Refresh == u.Refresh
}

// orElse returns t's access token if it hasn't expired, and otherwise err.
func (t Token) orElse(err error) (string, error) {
	if t.Rejected || (!t.Expiry.IsZero() && !time.Now().Before(t.Expiry)) {
		return "", err
	}
	return t.Access, nil
}

// needsRefresh reports whether t has expired or is about to.
func (t Token) needsRefresh() bool {
	return !t.Expiry.IsZero() && !time.Now().Add(refreshMargin).Before(t.Expiry)
}

// refreshable reports whether t can be renewed.
func (t Token) refreshable() bool {
	return t.Refresh != "" && (t.RefreshExpiry.IsZero() || !time.Now().After(t.RefreshExpiry))
}

// SignedIn reports whether a token is saved that GitHub hasn't rejected.
func (s *Session) SignedIn() bool {
	t, err := s.Store.Load()
	return err == nil && !t.Rejected
}

// SignIn saves the token a finished device flow returned.
func (s *Session) SignIn(t Token) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unsaved = nil
	return s.Store.Save(t)
}

// SignOut forgets the saved token.
func (s *Session) SignOut() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unsaved = nil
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

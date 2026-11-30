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

	"github.com/Joh221105/cubby/internal/layout"
	"github.com/Joh221105/cubby/internal/lock"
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
	// Lock is a file to lock while the store is checked and then changed, so
	// that another process sharing the store doesn't change it in between;
	// "" for none.
	Lock string

	// mu guards the fields below and makes checking the store and then
	// changing it one step. It's never held while talking to GitHub, or while
	// waiting for Lock.
	mu     sync.Mutex
	flight *refresh // the refresh in progress, if any; a refresh token works only once
	failed struct {
		token Token
		err   error
		at    time.Time
	}
	// When the store can't be changed, kept stands in for what it still
	// holds, stored, until that changes or the process ends.
	stored, kept Token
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
	ErrCantRenew = errors.New("couldn't renew your GitHub sign-in; try again later")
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
	// lockWait bounds the wait for another process to let go of Lock. Saving
	// takes it a fraction of a second, unless the keychain asks its user
	// something first.
	lockWait = time.Second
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
	token, f, err := s.join(ctx)
	if f == nil {
		return token, err
	}
	select {
	case <-f.done:
		return f.token, f.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// join returns the token to use or, if it needs refreshing, the refresh to
// wait for, starting one if there's none.
func (s *Session) join(ctx context.Context) (string, *refresh, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.load()
	if err != nil || !t.needsRefresh() {
		return t.Access, nil, err
	}
	if s.flight == nil {
		s.flight = &refresh{done: make(chan struct{}), err: ErrCantRenew}
		// Once GitHub has answered, the old refresh token is spent, so this
		// mustn't stop with its caller.
		go s.run(context.WithoutCancel(ctx), s.flight)
	}
	return "", s.flight, nil
}

func (s *Session) run(ctx context.Context, f *refresh) {
	ctx, cancel := context.WithTimeout(ctx, refreshTimeout)
	defer cancel()
	defer func() { // even if the refresh panics
		s.mu.Lock()
		defer s.mu.Unlock()
		s.flight = nil
		close(f.done)
	}()
	f.token, f.err = s.refresh(ctx)
}

// refresh renews the saved token. Only one runs at a time.
func (s *Session) refresh(ctx context.Context) (string, error) {
	t, err := s.reload()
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

// reload is load for callers that don't hold mu.
func (s *Session) reload() (Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load()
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

// exclusive locks mu and, so that other processes sharing the store don't
// change it meanwhile either, Lock. If Lock can't be had, it goes on without:
// a race that rarely happens is better than not being able to sign out.
func (s *Session) exclusive() (release func()) {
	var held *lock.Lock
	if s.Lock != "" {
		held, _ = lock.AcquireWithin(context.Background(), s.Lock, lockWait)
	}
	s.mu.Lock()
	return func() {
		s.mu.Unlock()
		if held != nil {
			_ = held.Release() // the OS does when the process ends
		}
	}
}

// keep saves the token that replaces old and returns it for use, unless the
// user signed out, or in as someone else, during the refresh.
func (s *Session) keep(old, fresh Token) (string, error) {
	defer s.exclusive()()
	saved, err := s.current()
	switch {
	case errors.Is(err, ErrNotSignedIn):
		return "", err
	case err == nil && !saved.same(old):
		return saved.orElse(ErrCantRenew)
	}
	_ = s.save(fresh) // if it can't be, signing in again is only needed after a restart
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
	if last {
		defer s.exclusive()()
	} else { // which changes nothing
		s.mu.Lock()
		defer s.mu.Unlock()
	}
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
	return "", true, errors.Join(ErrNotSignedIn, cause, s.save(saved))
}

// save replaces the stored token, or if the store can't be changed, stands
// the new one in for it. mu must be held.
func (s *Session) save(t Token) error {
	err := s.Store.Save(t)
	if err != nil {
		if stored, loadErr := s.Store.Load(); loadErr == nil {
			s.stored, s.kept = stored, t
		}
	}
	return err
}

// current returns the token in use, even a rejected one. mu must be held.
func (s *Session) current() (Token, error) {
	t, err := s.Store.Load()
	if err == nil && t.same(s.stored) {
		t = s.kept
	}
	return t, err
}

// load is current without sign-ins that are over. mu must be held.
func (s *Session) load() (Token, error) {
	t, err := s.current()
	if err == nil && (t.Rejected || (t.expired() && !t.refreshable())) {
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
	if t.Rejected || t.expired() {
		return "", err
	}
	return t.Access, nil
}

func (t Token) expired() bool {
	return !t.Expiry.IsZero() && !time.Now().Before(t.Expiry)
}

// needsRefresh reports whether t can be renewed and has expired or is about
// to.
func (t Token) needsRefresh() bool {
	return !t.Expiry.IsZero() && !time.Now().Add(refreshMargin).Before(t.Expiry) && t.refreshable()
}

// refreshable reports whether t can be renewed.
func (t Token) refreshable() bool {
	return t.Refresh != "" && (t.RefreshExpiry.IsZero() || !time.Now().After(t.RefreshExpiry))
}

// SignedIn reports whether a sign-in is saved that isn't over.
func (s *Session) SignedIn() bool {
	_, err := s.reload()
	return err == nil
}

// SignIn saves the token a finished device flow returned.
func (s *Session) SignIn(t Token) error {
	defer s.exclusive()()
	err := s.Store.Save(t)
	if err == nil {
		s.stored, s.kept = Token{}, Token{}
	}
	return err
}

// SignOut forgets the saved token.
func (s *Session) SignOut() error {
	defer s.exclusive()()
	return s.Store.Delete()
}

// TokenEnv names an access token to use instead of the saved sign-in, for
// scripts and CI.
const TokenEnv = "CUBBY_GITHUB_TOKEN"

// DefaultSession is the sign-in Cubby uses: the token in TokenEnv if it's
// set, and otherwise the one saved in the OS keychain.
func DefaultSession() *Session {
	s := &Session{Flow: NewDeviceFlow(ConfiguredClientID()), Store: DefaultKeychain}
	if token := os.Getenv(TokenEnv); token != "" {
		s.Store = envToken(token)
	} else if l, err := layout.Default(); err == nil {
		s.Lock = l.SignInLock()
	}
	return s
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

package github

import (
	"context"
	"encoding/json"
	"errors"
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

	mu sync.Mutex // one refresh at a time; a refresh token works only once
}

// refreshMargin renews tokens this long before they expire, so a request
// never starts with a token that runs out partway.
const refreshMargin = 2 * time.Minute

// Token returns a current access token, refreshing and saving it if it's
// about to expire. It returns ErrNotSignedIn when no one is signed in or the
// sign-in can no longer be renewed.
func (s *Session) Token(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.Store.Load()
	if err != nil {
		return "", err
	}
	now := time.Now()
	if t.Expiry.IsZero() || now.Add(refreshMargin).Before(t.Expiry) {
		return t.Access, nil
	}
	if t.Refresh == "" || (!t.RefreshExpiry.IsZero() && now.After(t.RefreshExpiry)) {
		return "", errors.Join(ErrNotSignedIn, s.Store.Delete())
	}
	fresh, err := s.Flow.Refresh(ctx, t.Refresh)
	if err != nil {
		return "", errors.Join(ErrNotSignedIn, err, s.Store.Delete())
	}
	return fresh.Access, s.Store.Save(fresh)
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

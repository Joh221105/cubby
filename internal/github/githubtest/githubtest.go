// Package githubtest is a fake GitHub for tests: repositories with branches,
// tags, and releases, source tarballs, private repositories that need a
// token, and the device sign-in flow.
package githubtest

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Token is the access token the fake accepts.
const Token = "ghu_test_token"

// Server is a fake api.github.com and github.com in one.
type Server struct {
	*httptest.Server

	mu    sync.Mutex
	repos map[string]*repo
	// PendingPolls is how many polls the device flow answers
	// authorization_pending to before handing out Token.
	PendingPolls int
	// SingleUse makes each refresh token work once, as GitHub's do.
	SingleUse bool
	// What the token endpoint answers instead of a token: an OAuth error
	// code (and its interval, for slow_down), or a body of any kind. An
	// unset TokenStatus is 200, which is what GitHub sends with errors too.
	TokenStatus   int
	TokenError    string
	TokenInterval int
	TokenBody     string
	// OnToken is called when the token endpoint gets a request.
	OnToken func()
	// CodeError is an OAuth error code to answer device code requests with.
	CodeError string
	// ExpiresIn is how many seconds device codes last; 900 if unset.
	ExpiresIn int

	spent map[string]bool // refresh tokens already used
}

type repo struct {
	private       bool
	revoked       bool // the user lost access
	defaultBranch string
	release       string
	refs          map[string]string            // tag, branch, or SHA → SHA
	commits       map[string]map[string]string // SHA → files
}

// New starts a fake GitHub, stopped when the test ends.
func New(t *testing.T) *Server {
	s := &Server{repos: map[string]*repo{}, spent: map[string]bool{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

// Push adds a commit with the given files to a repository, creating the
// repository on its first push, and points ref (a branch or tag) at it.
func (s *Server) Push(fullName string, private bool, ref, sha string, files map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.repos[fullName]
	if r == nil {
		r = &repo{private: private, defaultBranch: ref, refs: map[string]string{}, commits: map[string]map[string]string{}}
		s.repos[fullName] = r
	}
	r.commits[sha] = files
	r.refs[ref] = sha
	r.refs[sha] = sha
}

// Release marks tag as the repository's latest release.
func (s *Server) Release(fullName, tag string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.repos[fullName].release = tag
}

// Revoke takes away the user's access to a private repository.
func (s *Server) Revoke(fullName string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.repos[fullName].revoked = true
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	authed := r.Header.Get("Authorization") == "Bearer "+Token
	path := strings.Split(strings.Trim(r.URL.Path, "/"), "/")

	switch {
	case r.URL.Path == "/login/device/code":
		if s.CodeError != "" {
			writeJSON(w, map[string]string{"error": s.CodeError})
			return
		}
		writeJSON(w, map[string]any{"device_code": "dev-code", "user_code": "WDJB-MJHT",
			"verification_uri": s.URL + "/login/device", "expires_in": cmp.Or(s.ExpiresIn, 900), "interval": 0})
	case r.URL.Path == "/login/oauth/access_token":
		s.token(w, r)
	case r.URL.Path == "/user" && !authed:
		http.Error(w, `{"message":"Bad credentials"}`, http.StatusUnauthorized)
	case r.URL.Path == "/user":
		writeJSON(w, map[string]string{"login": "friend"})
	case len(path) >= 3 && path[0] == "repos":
		s.repoRequest(w, path[1]+"/"+path[2], path[3:], authed)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) repoRequest(w http.ResponseWriter, fullName string, rest []string, authed bool) {
	rp := s.repos[fullName]
	if rp == nil || (rp.private && (!authed || rp.revoked)) {
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
		return
	}
	switch {
	case len(rest) == 0:
		writeJSON(w, map[string]any{"full_name": fullName, "private": rp.private,
			"default_branch": rp.defaultBranch, "owner": map[string]string{"login": strings.Split(fullName, "/")[0]}})
	case len(rest) == 2 && rest[0] == "releases" && rest[1] == "latest" && rp.release != "":
		writeJSON(w, map[string]string{"tag_name": rp.release})
	case len(rest) == 2 && rest[0] == "commits" && rp.refs[rest[1]] != "":
		_, _ = fmt.Fprint(w, rp.refs[rest[1]])
	case len(rest) == 2 && rest[0] == "tarball" && rp.commits[rest[1]] != nil:
		_, _ = w.Write(tarball(strings.ReplaceAll(fullName, "/", "-")+"-"+rest[1][:7], rp.commits[rest[1]]))
	default:
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
	}
}

func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if s.OnToken != nil {
		s.OnToken()
	}
	if s.TokenBody != "" {
		w.WriteHeader(cmp.Or(s.TokenStatus, http.StatusOK))
		_, _ = fmt.Fprint(w, s.TokenBody)
		return
	}
	if s.TokenError != "" {
		w.WriteHeader(cmp.Or(s.TokenStatus, http.StatusOK))
		writeJSON(w, map[string]any{"error": s.TokenError, "interval": s.TokenInterval})
		return
	}
	if refresh := r.Form.Get("refresh_token"); s.SingleUse && r.Form.Get("grant_type") == "refresh_token" {
		if s.spent[refresh] {
			writeJSON(w, map[string]string{"error": "bad_refresh_token"})
			return
		}
		s.spent[refresh] = true
	}
	if r.Form.Get("grant_type") == "refresh_token" {
		writeJSON(w, map[string]any{"access_token": Token, "refresh_token": "ghr_refreshed",
			"expires_in": 28800, "refresh_token_expires_in": 15897600})
		return
	}
	if s.PendingPolls > 0 {
		s.PendingPolls--
		writeJSON(w, map[string]string{"error": "authorization_pending"})
		return
	}
	writeJSON(w, map[string]any{"access_token": Token, "refresh_token": "ghr_test",
		"expires_in": 28800, "refresh_token_expires_in": 15897600})
}

// tarball is a source archive like GitHub's: the files under one top folder.
func tarball(top string, files map[string]string) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		_ = tw.WriteHeader(&tar.Header{Name: top + "/" + name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
		_, _ = tw.Write([]byte(body))
	}
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

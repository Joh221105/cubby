package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTheWindowHasAContentSecurityPolicy(t *testing.T) {
	ctx := t.Context()
	s, _ := startService(t)
	importSite(t, s, "1.0.0")
	policy := func(next http.Handler, path string) string {
		rec := httptest.NewRecorder()
		withContentSecurityPolicy(next).ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil))
		return rec.Header().Get("Content-Security-Policy")
	}

	page := http.FileServerFS(assets)
	got := policy(page, "/")
	if got != contentSecurityPolicy {
		t.Errorf("the page's policy = %q", got)
	}
	for _, unsafe := range []string{"unsafe", "*", "http:", "https:", "blob:"} {
		if strings.Contains(got, unsafe) {
			t.Errorf("the page's policy allows %s: %q", unsafe, got)
		}
	}
	// An app's own files keep their stricter policy.
	if got := policy(s, "/dev.john.site/icon.png"); !strings.Contains(got, "sandbox") {
		t.Errorf("an app file's policy = %q, want it sandboxed", got)
	}

	// Vite's dev server can't work under it.
	t.Setenv(devServerEnv, "http://127.0.0.1:9245")
	if got := policy(page, "/"); got != "" {
		t.Errorf("the policy under wails3 dev = %q, want none", got)
	}
}

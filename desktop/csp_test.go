package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The policy is checked against the options main starts Cubby with, and
// spelled out, so that neither dropping nor loosening it goes unnoticed.
func TestTheWindowHasAContentSecurityPolicy(t *testing.T) {
	assets := appOptions(&LibraryService{}).Assets
	if assets.Middleware == nil {
		t.Fatal("Cubby's window has no middleware, so no policy")
	}
	got := directives(policyOf(t, assets.Middleware, assets.Handler, "/"))
	want := map[string]string{
		"default-src":     "'none'",
		"script-src":      "'self'",
		"style-src":       "'self'",
		"img-src":         "'self'",
		"connect-src":     "'self'",
		"base-uri":        "'none'",
		"form-action":     "'none'",
		"frame-ancestors": "'none'",
	}
	for name, value := range want {
		if got[name] != value {
			t.Errorf("%s = %q, want %q", name, got[name], value)
		}
	}
	for name := range got {
		if want[name] == "" {
			t.Errorf("unexpected directive %s %q", name, got[name])
		}
	}
}

func TestAppFilesKeepTheirOwnPolicy(t *testing.T) {
	s, _ := startService(t)
	importSite(t, s, "1.0.0")
	got := directives(policyOf(t, appOptions(s).Assets.Middleware, s, "/dev.john.site/icon.png"))
	if _, sandboxed := got["sandbox"]; !sandboxed || got["default-src"] != "'none'" || got["script-src"] != "" {
		t.Errorf("an app file's policy = %v, want it sandboxed", got)
	}
}

// Vite's dev server can't work under the policy, but only `wails3 dev` uses
// it: a production build has the policy whatever its environment says.
func TestOnlyDevBuildsGoWithoutAPolicy(t *testing.T) {
	for _, dev := range []bool{true, false} {
		t.Setenv("FRONTEND_DEVSERVER_URL", "")
		if usesDevServer(dev) {
			t.Errorf("usesDevServer(%v) without a dev server", dev)
		}
		t.Setenv("FRONTEND_DEVSERVER_URL", "http://127.0.0.1:9245")
		if usesDevServer(dev) != dev {
			t.Errorf("usesDevServer(%v) with a dev server = %v", dev, !dev)
		}
	}
	page := http.NotFoundHandler()
	got := policyOf(t, appOptions(&LibraryService{}).Assets.Middleware, page, "/")
	if (got == "") != devBuild {
		t.Errorf("the policy with a dev server set = %q in a build with devBuild %v", got, devBuild)
	}
}

func policyOf(t *testing.T, middleware application.Middleware, next http.Handler, path string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	middleware(next).ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
	return rec.Header().Get("Content-Security-Policy")
}

func directives(policy string) map[string]string {
	found := make(map[string]string)
	for directive := range strings.SplitSeq(policy, ";") {
		name, value, _ := strings.Cut(strings.TrimSpace(directive), " ")
		found[name] = value
	}
	return found
}

package main

import (
	"net/http"
	"os"
)

// contentSecurityPolicy lets Cubby's window load only Cubby's own files and
// call only its own services. The window shows text and images that come with
// other people's apps, and it can call services that launch apps. If something
// in those ever got past React's escaping, it still couldn't run script or
// load anything from elsewhere. (Wails runs its own script in the page from
// outside it, where the policy doesn't apply.)
const contentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; " +
	"connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// usesDevServer reports whether the window shows pages from Vite's dev server,
// which need inline script and a WebSocket, so can't have the policy. Wails
// proxies the server `wails3 dev` names in the environment, in dev builds only.
func usesDevServer(dev bool) bool {
	return dev && os.Getenv("FRONTEND_DEVSERVER_URL") != ""
}

// withContentSecurityPolicy adds the policy to everything Cubby's window
// loads. App files replace it with a stricter one (see files.go).
func withContentSecurityPolicy(next http.Handler) http.Handler {
	if usesDevServer(devBuild) {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
		next.ServeHTTP(w, r)
	})
}

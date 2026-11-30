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

// devServerEnv is set by `wails3 dev`, where Wails proxies Vite's dev server.
// Its pages need inline script and a WebSocket, so the policy is left off.
const devServerEnv = "FRONTEND_DEVSERVER_URL"

// withContentSecurityPolicy adds the policy to everything Cubby's window
// loads. App files replace it with a stricter one (see files.go).
func withContentSecurityPolicy(next http.Handler) http.Handler {
	if os.Getenv(devServerEnv) != "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
		next.ServeHTTP(w, r)
	})
}

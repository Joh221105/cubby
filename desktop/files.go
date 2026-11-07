package main

import (
	"net/http"
	"path"
	"strings"
)

// appFileTypes are the files the UI may load from an app's installed copy:
// images for its icon, screenshots, and README. Anything else, such as an
// HTML page that could run script in Cubby's window, is refused.
var appFileTypes = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".webp": "image/webp",
	".avif": "image/avif",
	".svg":  "image/svg+xml",
	".ico":  "image/x-icon",
}

// appFilesRoute is where the UI loads app images: /app-files/<app id>/<path>.
const appFilesRoute = "/app-files"

// ServeHTTP serves app images under appFilesRoute, which Wails strips from
// the path before calling it.
func (s *LibraryService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id, rel, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	contentType := appFileTypes[strings.ToLower(path.Ext(rel))]
	if !ok || contentType == "" || s.lib == nil {
		http.NotFound(w, r)
		return
	}
	file, err := s.lib.AppFile(r.Context(), id, rel)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("X-Content-Type-Options", "nosniff")
	// Even opened directly, an app's SVG can't run script or load anything.
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	h.Set("Cache-Control", "no-cache") // a new version can replace the same path
	http.ServeFile(w, r, file)
}

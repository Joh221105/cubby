package staticserve

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServesTheFolder(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<h1>Textbook</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Start(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(s.URL(), "http://127.0.0.1:") {
		t.Errorf("URL() = %q, want a localhost URL", s.URL())
	}

	body, header := get(t, s.URL())
	if body != "<h1>Textbook</h1>" || header.Get("Cache-Control") != "no-store" {
		t.Errorf("GET / = %q (Cache-Control %q), want the index page, uncached", body, header.Get("Cache-Control"))
	}

	if err := s.Stop(); err != nil {
		t.Fatal(err)
	}
	if err := s.Err(); err != nil {
		t.Errorf("Err() after Stop = %v, want nil", err)
	}
	if _, err := http.Get(s.URL()); err == nil {
		t.Error("server still answers after Stop")
	}
}

func TestStartRejectsAMissingFolder(t *testing.T) {
	if _, err := Start(filepath.Join(t.TempDir(), "missing"), 0); err == nil {
		t.Error("Start succeeded for a missing folder")
	}
}

func get(t *testing.T, url string) (string, http.Header) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close() //nolint:errcheck // test helper
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body), resp.Header
}

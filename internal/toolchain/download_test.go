package toolchain

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Joh221105/cubby/internal/github/httpclient"
)

// serving returns a Manager whose downloads all come from handler.
func serving(t *testing.T, handler http.HandlerFunc) (*Manager, string) {
	t.Helper()
	s := httptest.NewServer(handler)
	t.Cleanup(s.Close)
	m := New(t.TempDir())
	m.NodeDist, m.UVReleases = s.URL, s.URL
	return m, s.URL
}

// deadline is when a test that should fail much sooner has failed to.
func deadline(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func assertEmpty(t *testing.T, dir string) {
	t.Helper()
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("a failed download left %v, %v", entries, err)
	}
}

func TestDownloadsAreCapped(t *testing.T) {
	m, url := serving(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, strings.Repeat("x", 1000))
	})
	m.maxDownload = 999
	if _, err := m.fetch(deadline(t), url, "", m.dir); !errors.Is(err, httpclient.ErrTooLarge) {
		t.Errorf("fetch() = %v, want ErrTooLarge", err)
	}
	assertEmpty(t, m.dir)
}

func TestDownloadsThatStopPartway(t *testing.T) {
	done := make(chan struct{})
	m, url := serving(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "half")
		_ = http.NewResponseController(w).Flush()
		<-done
	})
	t.Cleanup(func() { close(done) })
	m.client = httpclient.Timeouts{Connect: time.Second, Headers: time.Second, Stall: 100 * time.Millisecond}.Client()
	if _, err := m.fetch(deadline(t), url, "", m.dir); !errors.Is(err, httpclient.ErrStalled) {
		t.Errorf("fetch() = %v, want ErrStalled", err)
	}
	assertEmpty(t, m.dir)
}

func TestDownloadsThatAreCutOff(t *testing.T) {
	m, url := serving(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "1000")
		_, _ = io.WriteString(w, "half")
	})
	if _, err := m.fetch(deadline(t), url, "", m.dir); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("fetch() = %v, want an unexpected EOF", err)
	}
	assertEmpty(t, m.dir)
}

func TestDownloadsDontWaitForever(t *testing.T) {
	if c := New("").client; c == http.DefaultClient || c.Timeout != 0 {
		t.Error("New needs timeouts for each wait, and none for a whole download")
	}
}

func TestNodeWithABrokenServer(t *testing.T) {
	const index = `[{"version":"v24.1.0"}]`
	file, err := nodeArchive("24.1.0")
	if err != nil {
		t.Skip(err)
	}
	for name, c := range map[string]struct {
		files map[string]string
		says  string
	}{
		"no index":              {nil, "404"},
		"an index that's HTML":  {map[string]string{"/index.json": "<html>"}, "list of Node releases"},
		"no checksums":          {map[string]string{"/index.json": index}, "404"},
		"no checksum for it":    {map[string]string{"/index.json": index, "/v24.1.0/SHASUMS256.txt": "abc  other.tar.gz\n"}, "no published checksum"},
		"too many checksums":    {map[string]string{"/index.json": index, "/v24.1.0/SHASUMS256.txt": strings.Repeat("x", 2<<20)}, "too large"},
		"no archive":            {map[string]string{"/index.json": index, "/v24.1.0/SHASUMS256.txt": "abc  " + file}, "404"},
		"only newer prerelease": {map[string]string{"/index.json": `[{"version":"v24.0.0-rc.1"}]`}, "no Node 24 release"},
	} {
		t.Run(name, func(t *testing.T) {
			m, _ := serving(t, func(w http.ResponseWriter, r *http.Request) {
				if body, ok := c.files[r.URL.Path]; ok {
					_, _ = io.WriteString(w, body)
					return
				}
				http.NotFound(w, r)
			})
			if _, err := m.Node(deadline(t), "24", io.Discard); err == nil || !strings.Contains(err.Error(), c.says) {
				t.Errorf("Node() = %v, want it to say %q", err, c.says)
			}
		})
	}

	m, _ := serving(t, nil)
	m.NodeDist = "http://127.0.0.1:1" // nothing listens there
	if _, err := m.Node(deadline(t), "24", io.Discard); err == nil || !strings.Contains(err.Error(), "downloading") {
		t.Errorf("Node() offline = %v", err)
	}
}

func TestChecksumFor(t *testing.T) {
	list := "aaa  node.zip\r\nbbb *uv.tar.gz\nnot a checksum line\n"
	for file, want := range map[string]string{"node.zip": "aaa", "uv.tar.gz": "bbb"} {
		if got, err := checksumFor(list, file); err != nil || got != want {
			t.Errorf("checksumFor(%s) = %q, %v; want %q", file, got, err, want)
		}
	}
	if got, err := checksumFor(list, "zip"); err == nil {
		t.Errorf("checksumFor(zip) = %q, want an error", got)
	}
}

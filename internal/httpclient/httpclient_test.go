package httpclient

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

var quick = Timeouts{Connect: 200 * time.Millisecond, Headers: 200 * time.Millisecond, Stall: 200 * time.Millisecond}

// serve starts a server whose handlers are released when the test ends.
func serve(t *testing.T, h func(w http.ResponseWriter, done <-chan struct{})) string {
	t.Helper()
	done := make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { h(w, done) }))
	t.Cleanup(func() { close(done); s.Close() })
	return s.URL
}

// deadline is when a test that should time out much sooner has failed.
func deadline(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// assertTimeout checks that err is a client's own timeout, not deadline's.
func assertTimeout(ctx context.Context, t *testing.T, err error) {
	t.Helper()
	if ne := net.Error(nil); !errors.As(err, &ne) || !ne.Timeout() || ctx.Err() != nil {
		t.Errorf("get = %v (deadline: %v), want a timeout of the client's", err, ctx.Err())
	}
}

func get(t *testing.T, c *http.Client, url string) (*http.Response, error) {
	t.Helper()
	return getContext(deadline(t), t, c, url)
}

func getContext(ctx context.Context, t *testing.T, c *http.Client, url string) (*http.Response, error) {
	t.Helper()
	t.Cleanup(c.CloseIdleConnections)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Do(req)
	if err == nil {
		t.Cleanup(func() { _ = resp.Body.Close() })
	}
	return resp, err
}

func TestAServerThatNeverAnswersTimesOut(t *testing.T) {
	url := serve(t, func(_ http.ResponseWriter, done <-chan struct{}) { <-done })
	ctx := deadline(t)
	_, err := getContext(ctx, t, quick.Client(), url)
	assertTimeout(ctx, t, err)
}

func TestAServerThatNeverFinishesTheHandshakeTimesOut(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0") // accepts connections, then says nothing
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	ctx := deadline(t)
	_, err = getContext(ctx, t, quick.Client(), "https://"+l.Addr().String())
	assertTimeout(ctx, t, err)
}

func TestAResponseThatStopsPartwayFails(t *testing.T) {
	url := serve(t, func(w http.ResponseWriter, done <-chan struct{}) {
		_, _ = io.WriteString(w, "half")
		_ = http.NewResponseController(w).Flush()
		<-done
	})
	resp, err := get(t, quick.Client(), url)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(resp.Body)
	if !errors.Is(err, ErrStalled) || string(data) != "half" {
		t.Errorf("read %q, %v; want ErrStalled", data, err)
	}
}

// GitHub and nodejs.org speak HTTP/2, which times its own waits.
func TestTimeoutsApplyToHTTP2(t *testing.T) {
	done := make(chan struct{})
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/stall" {
			_, _ = io.WriteString(w, "half")
			_ = http.NewResponseController(w).Flush()
		}
		<-done
	}))
	s.EnableHTTP2 = true
	s.StartTLS()
	t.Cleanup(func() { close(done); s.Close() })
	c := quick.Client()
	roots := x509.NewCertPool()
	roots.AddCert(s.Certificate())
	c.Transport.(*stallGuard).next.(*http.Transport).TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}

	ctx := deadline(t)
	_, err := getContext(ctx, t, c, s.URL+"/silent")
	assertTimeout(ctx, t, err)
	resp, err := get(t, c, s.URL+"/stall")
	if err != nil {
		t.Fatal(err)
	}
	if resp.ProtoMajor != 2 {
		t.Fatalf("used %s, want HTTP/2", resp.Proto)
	}
	if data, err := io.ReadAll(resp.Body); !errors.Is(err, ErrStalled) {
		t.Errorf("read %q, %v; want ErrStalled", data, err)
	}
}

// A download may take far longer than any one timeout, as long as something
// keeps arriving, and its reader may be slow too.
func TestSlowDownloadsFinish(t *testing.T) {
	const pieces = 12
	url := serve(t, func(w http.ResponseWriter, _ <-chan struct{}) {
		for range pieces {
			_, _ = io.WriteString(w, "x")
			_ = http.NewResponseController(w).Flush()
			time.Sleep(50 * time.Millisecond)
		}
	})
	resp, err := get(t, quick.Client(), url)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * quick.Stall) // a reader busy unpacking
	if data, err := io.ReadAll(resp.Body); err != nil || len(data) != pieces {
		t.Errorf("read %d bytes, %v; want %d", len(data), err, pieces)
	}
}

func TestCancelingIsNotAStall(t *testing.T) {
	url := serve(t, func(w http.ResponseWriter, done <-chan struct{}) {
		w.WriteHeader(http.StatusOK)
		_ = http.NewResponseController(w).Flush()
		<-done
	})
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := New()
	t.Cleanup(c.CloseIdleConnections)
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close() //nolint:errcheck // read-only
	time.AfterFunc(20*time.Millisecond, cancel)
	if _, err := io.ReadAll(resp.Body); !errors.Is(err, context.Canceled) {
		t.Errorf("read = %v, want context.Canceled", err)
	}
}

func TestRedirects(t *testing.T) {
	for _, c := range []struct {
		from, to string
		keeps    bool
		fails    bool
	}{
		{from: "https://api.github.com/repos/a/b", to: "https://api.github.com/repositories/1", keeps: true},
		{from: "https://api.github.com/x", to: "https://codeload.github.com/x"},
		{from: "https://github.com/x", to: "https://evil.github.com/x"},
		{from: "https://api.github.com/x", to: "https://api.github.com:8443/x"},
		{from: "https://api.github.com/x", to: "http://api.github.com/x", fails: true},
		{from: "http://127.0.0.1:1/x", to: "http://127.0.0.1:2/x"},
	} {
		req := request(t, c.to)
		req.Header.Set("Authorization", "Bearer secret")
		err := checkRedirect(req, []*http.Request{request(t, c.from)})
		if (err != nil) != c.fails {
			t.Errorf("%s to %s: error = %v, want one: %v", c.from, c.to, err, c.fails)
		}
		if kept := req.Header.Get("Authorization") != ""; err == nil && kept != c.keeps {
			t.Errorf("%s to %s: kept Authorization = %v, want %v", c.from, c.to, kept, c.keeps)
		}
	}

	url := ""
	url = serve(t, func(w http.ResponseWriter, _ <-chan struct{}) {
		w.Header().Set("Location", url)
		w.WriteHeader(http.StatusFound)
	})
	if _, err := get(t, New(), url); err == nil || !strings.Contains(err.Error(), "redirects") {
		t.Errorf("an endless redirect = %v", err)
	}
}

func request(t *testing.T, rawURL string) *http.Request {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Request{URL: u, Header: http.Header{}}
}

func TestLimit(t *testing.T) {
	for _, c := range []struct {
		size int
		ok   bool
	}{{0, true}, {9, true}, {10, true}, {11, false}, {1000, false}} {
		for name, wrap := range map[string]func(io.Reader) io.Reader{
			"whole":     func(r io.Reader) io.Reader { return r },
			"bytewise":  iotest.OneByteReader,
			"data+EOF":  iotest.DataErrReader,
			"half size": iotest.HalfReader,
		} {
			data, err := io.ReadAll(Limit(wrap(bytes.NewReader(make([]byte, c.size))), 10))
			if c.ok && (err != nil || len(data) != c.size) {
				t.Errorf("%s: %d bytes = %d, %v", name, c.size, len(data), err)
			}
			if !c.ok && (!errors.Is(err, ErrTooLarge) || len(data) > 10) {
				t.Errorf("%s: %d bytes = %d, %v; want ErrTooLarge", name, c.size, len(data), err)
			}
		}
	}
}

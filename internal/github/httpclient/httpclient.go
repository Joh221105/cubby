// Package httpclient makes the HTTP clients Cubby downloads with. They give
// up on servers that stop responding, but never on downloads that are only
// slow, and they keep credentials on the server they were meant for.
package httpclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"
)

// Errors reading a response.
var (
	// ErrStalled means the server stopped sending partway through a response.
	ErrStalled = errors.New("the server stopped responding")
	// ErrTooLarge means a response went past its Limit.
	ErrTooLarge = errors.New("the download is too large")
)

// Timeouts bound each wait on a server. There's deliberately none for a
// whole request, which would fail large downloads on slow connections.
type Timeouts struct {
	Connect time.Duration // to connect, and then to agree on encryption
	Headers time.Duration // from the request to the start of its response
	Stall   time.Duration // between two pieces of a response
}

// Default is what New uses. Headers leaves GitHub time to build a source
// archive, which it does before answering.
var Default = Timeouts{Connect: 15 * time.Second, Headers: time.Minute, Stall: time.Minute}

const (
	maxRedirects = 10
	// How long an HTTP/2 connection may be silent before it's checked, and
	// how long that check may take, so that one that died, such as while the
	// computer slept, isn't used again.
	pingAfter   = 15 * time.Second
	pingTimeout = 15 * time.Second
)

// New returns a client with the default timeouts.
func New() *http.Client {
	return Default.Client()
}

// Client returns a client with these timeouts.
func (t Timeouts) Client() *http.Client {
	tr := &http.Transport{Proxy: http.ProxyFromEnvironment, ForceAttemptHTTP2: true}
	if d, ok := http.DefaultTransport.(*http.Transport); ok {
		tr = d.Clone()
	}
	tr.DialContext = (&net.Dialer{Timeout: t.Connect, KeepAlive: 30 * time.Second}).DialContext
	tr.TLSHandshakeTimeout = t.Connect
	tr.ResponseHeaderTimeout = t.Headers
	tr.HTTP2 = &http.HTTP2Config{SendPingTimeout: pingAfter, PingTimeout: pingTimeout}
	return &http.Client{Transport: &stallGuard{next: tr, stall: t.Stall}, CheckRedirect: checkRedirect}
}

// checkRedirect is stricter than net/http, which sends Authorization on to
// subdomains, other ports, and plain HTTP versions of the same host.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return fmt.Errorf("stopped after %d redirects", maxRedirects)
	}
	if via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme != "https" {
		return fmt.Errorf("refusing a redirect from https to %s", req.URL.Scheme)
	}
	if !sameOrigin(req.URL, via[0].URL) {
		req.Header.Del("Authorization")
	}
	return nil
}

func sameOrigin(a, b *url.URL) bool {
	return a.Scheme == b.Scheme && a.Host == b.Host
}

// stallGuard fails response bodies that go quiet for too long.
type stallGuard struct {
	next  http.RoundTripper
	stall time.Duration
}

func (g *stallGuard) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx, cancel := context.WithCancelCause(req.Context())
	resp, err := g.next.RoundTrip(req.WithContext(ctx))
	if err != nil {
		cancel(err)
		return nil, err
	}
	resp.Body = &guardedBody{ReadCloser: resp.Body, ctx: ctx, cancel: cancel, stall: g.stall}
	return resp, nil
}

// CloseIdleConnections is what http.Client.CloseIdleConnections calls.
func (g *stallGuard) CloseIdleConnections() {
	if c, ok := g.next.(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
}

// guardedBody cancels its request when a read takes too long. Only reads are
// timed, so a reader may take as long as it likes between them.
type guardedBody struct {
	io.ReadCloser
	ctx    context.Context
	cancel context.CancelCauseFunc
	stall  time.Duration
}

func (b *guardedBody) Read(p []byte) (int, error) {
	timer := time.AfterFunc(b.stall, func() { b.cancel(ErrStalled) })
	n, err := b.ReadCloser.Read(p)
	timer.Stop()
	if err != nil && !errors.Is(err, io.EOF) && errors.Is(context.Cause(b.ctx), ErrStalled) {
		err = ErrStalled
	}
	return n, err
}

func (b *guardedBody) Close() error {
	err := b.ReadCloser.Close()
	b.cancel(nil)
	return err
}

// Limit returns a reader of r that fails with ErrTooLarge after limit bytes,
// rather than ending early as io.LimitReader does.
func Limit(r io.Reader, limit int64) io.Reader {
	return &limited{r: r, limit: limit, left: limit}
}

type limited struct {
	r           io.Reader
	limit, left int64
}

func (l *limited) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	// One byte past the limit tells a response that's too large from one
	// that just fits.
	if int64(len(p)) > l.left+1 {
		p = p[:l.left+1]
	}
	n, err := l.r.Read(p)
	if int64(n) > l.left {
		n = int(l.left)
		l.left = 0
		return n, fmt.Errorf("%w (over %d MB)", ErrTooLarge, l.limit>>20)
	}
	l.left -= int64(n)
	return n, err
}

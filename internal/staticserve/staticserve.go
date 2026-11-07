// Package staticserve is Cubby's built-in web server for static-site apps:
// it serves one folder on localhost, so apps with no runtime still open in
// the browser like any other web app.
package staticserve

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"
)

// Server serves one folder on 127.0.0.1.
type Server struct {
	srv  *http.Server
	url  string
	done chan struct{}
	err  error // set before done closes
}

// Start serves dir on the given port, or on any free port if port is 0.
func Start(dir string, port int) (*Server, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a folder", dir)
	}
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return nil, err
	}

	s := &Server{
		srv: &http.Server{
			Handler:           noCache(http.FileServerFS(os.DirFS(dir))),
			ReadHeaderTimeout: 10 * time.Second,
		},
		url:  fmt.Sprintf("http://%s/", listener.Addr()),
		done: make(chan struct{}),
	}
	go func() {
		if err := s.srv.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			s.err = err
		}
		close(s.done)
	}()
	return s, nil
}

// URL is the address the folder is served at, ending in a slash.
func (s *Server) URL() string {
	return s.url
}

// Done is closed once the server has stopped.
func (s *Server) Done() <-chan struct{} {
	return s.done
}

// Err is why the server stopped, once Done is closed: nil after Stop.
func (s *Server) Err() error {
	<-s.done
	return s.err
}

// Stop stops the server, giving open requests a moment to finish.
func (s *Server) Stop() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := s.srv.Shutdown(ctx)
	<-s.done
	return err
}

// noCache makes the browser fetch fresh files, so an updated app never shows
// stale pages from an earlier version.
func noCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

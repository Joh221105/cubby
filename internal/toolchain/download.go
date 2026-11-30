package toolchain

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/Joh221105/cubby/internal/github/httpclient"
)

// fetch downloads url into a temporary file in dir and checks that its
// SHA-256 is wantSum. The caller removes the file.
func (m *Manager) fetch(ctx context.Context, url, wantSum, dir string) (string, error) {
	body, err := m.get(ctx, url)
	if err != nil {
		return "", err
	}
	defer body.Close() //nolint:errcheck // read-only; errors surface through io.Copy

	f, err := os.CreateTemp(dir, ".download-")
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(f, h), httpclient.Limit(body, m.maxDownload))
	if err := errors.Join(copyErr, f.Close()); err != nil {
		return "", errors.Join(fmt.Errorf("downloading %s: %w", url, err), os.Remove(f.Name()))
	}
	if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, wantSum) {
		return "", errors.Join(fmt.Errorf("%s doesn't match its checksum (got %s, want %s)", url, got, wantSum), os.Remove(f.Name()))
	}
	return f.Name(), nil
}

// get starts a GET request and fails on any non-200 response.
func (m *Manager) get(ctx context.Context, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := m.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("downloading %s: %w", url, err)
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close() // the status is the error worth reporting
		return nil, fmt.Errorf("downloading %s: %s", url, resp.Status)
	}
	return resp.Body, nil
}

// getText downloads a small text file, such as a checksum list.
func (m *Manager) getText(ctx context.Context, url string) (string, error) {
	body, err := m.get(ctx, url)
	if err != nil {
		return "", err
	}
	defer body.Close() //nolint:errcheck // read-only
	data, err := io.ReadAll(httpclient.Limit(body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("downloading %s: %w", url, err)
	}
	return string(data), nil
}

// checksumFor finds file's SHA-256 in a checksum list ("<sum>  <file>" lines).
func checksumFor(list, file string) (string, error) {
	for _, line := range strings.Split(list, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == file {
			return fields[0], nil
		}
	}
	return "", fmt.Errorf("no published checksum for %s", file)
}

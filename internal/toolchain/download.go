package toolchain

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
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
	_, copyErr := io.Copy(io.MultiWriter(f, h), body)
	if err := errors.Join(copyErr, f.Close()); err != nil {
		return "", errors.Join(fmt.Errorf("downloading %s: %w", url, err), os.Remove(f.Name()))
	}
	if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, wantSum) {
		return "", errors.Join(fmt.Errorf("%s doesn't match its published checksum (got %s, want %s)", url, got, wantSum), os.Remove(f.Name()))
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
	data, err := io.ReadAll(io.LimitReader(body, 1<<20))
	return string(data), err
}

// extract unpacks a .tar.gz or .zip archive into dst, which must not exist.
// Entries that would land outside dst are refused.
func extract(archive, name, dst string) error {
	if err := os.Mkdir(dst, 0o755); err != nil {
		return err
	}
	switch {
	case strings.HasSuffix(name, ".tar.gz"):
		return extractTarGz(archive, dst)
	case strings.HasSuffix(name, ".zip"):
		return extractZip(archive, dst)
	}
	return fmt.Errorf("don't know how to unpack %s", name)
}

func extractTarGz(archive, dst string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck // read-only
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		target, err := within(dst, hdr.Name)
		if err != nil {
			return err
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(target, 0o755)
		case tar.TypeReg:
			err = writeFile(target, tr, fs.FileMode(hdr.Mode).Perm())
		case tar.TypeSymlink:
			if _, linkErr := within(dst, path.Join(path.Dir(hdr.Name), hdr.Linkname)); linkErr != nil || path.IsAbs(hdr.Linkname) {
				return fmt.Errorf("%s links outside the archive", hdr.Name)
			}
			if err = os.MkdirAll(filepath.Dir(target), 0o755); err == nil {
				err = os.Symlink(hdr.Linkname, target)
			}
		}
		if err != nil {
			return err
		}
	}
}

func extractZip(archive, dst string) error {
	r, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer r.Close() //nolint:errcheck // read-only
	for _, f := range r.File {
		target, err := within(dst, f.Name)
		if err != nil {
			return err
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		err = writeFile(target, rc, f.Mode().Perm()|0o600)
		if err := errors.Join(err, rc.Close()); err != nil {
			return err
		}
	}
	return nil
}

func writeFile(path string, r io.Reader, perm fs.FileMode) (err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	_, err = io.Copy(f, r)
	return err
}

// within joins an archive entry's name onto dst, refusing names that escape
// it ("../x", "/etc/x").
func within(dst, name string) (string, error) {
	rel := path.Clean(strings.ReplaceAll(name, `\`, "/"))
	if path.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", fmt.Errorf("archive entry %q points outside its folder", name)
	}
	return filepath.Join(dst, filepath.FromSlash(rel)), nil
}

// onlyChild returns the single folder inside dir; release archives wrap
// their contents in one top-level folder.
func onlyChild(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	if len(entries) != 1 || !entries[0].IsDir() {
		return dir, nil // unwrapped archive
	}
	return filepath.Join(dir, entries[0].Name()), nil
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

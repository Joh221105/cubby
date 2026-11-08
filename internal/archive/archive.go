// Package archive unpacks .tar.gz and .zip archives safely: an entry that
// would land outside the destination, through its name or a symlink, is
// refused rather than written.
package archive

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Extract unpacks the .tar.gz or .zip file at path into dst, which must not
// exist. name is the archive's file name, which says its format. Entries
// that would land outside dst are refused.
func Extract(path, name, dst string) error {
	switch {
	case strings.HasSuffix(name, ".tar.gz") || strings.HasSuffix(name, ".tgz"):
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close() //nolint:errcheck // read-only
		return ExtractTarGz(f, dst)
	case strings.HasSuffix(name, ".zip"):
		if err := os.Mkdir(dst, 0o755); err != nil {
			return err
		}
		return extractZip(path, dst)
	}
	return fmt.Errorf("don't know how to unpack %s", name)
}

// ExtractTarGz unpacks a gzipped tar stream into dst, which must not exist.
// Entries that would land outside dst are refused.
func ExtractTarGz(r io.Reader, dst string) error {
	if err := os.Mkdir(dst, 0o755); err != nil {
		return err
	}
	gz, err := gzip.NewReader(r)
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

// OnlyChild returns the single folder inside dir, or dir itself if it holds
// anything else. Release and source archives wrap their contents in one
// top-level folder.
func OnlyChild(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	if len(entries) != 1 || !entries[0].IsDir() {
		return dir, nil // unwrapped archive
	}
	return filepath.Join(dir, entries[0].Name()), nil
}

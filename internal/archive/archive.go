// Package archive unpacks .tar.gz and .zip archives safely: an entry that
// would land outside the destination, through its name or through symlinks, is
// refused rather than written, and so is an archive that unpacks to more than
// DefaultLimits.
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
		return extractZip(path, dst, DefaultLimits)
	}
	return fmt.Errorf("don't know how to unpack %s", name)
}

// ExtractTarGz unpacks a gzipped tar stream into dst, which must not exist.
// Entries that would land outside dst are refused.
func ExtractTarGz(r io.Reader, dst string) error {
	return extractTarGz(r, dst, DefaultLimits)
}

func extractTarGz(r io.Reader, dst string, limits Limits) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	return Unpack(dst, limits, func(f *Folder) error {
		return unpackTar(tar.NewReader(gz), f)
	})
}

func unpackTar(tr *tar.Reader, f *Folder) error {
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			err = f.Dir(hdr.Name)
		case tar.TypeReg:
			err = f.File(hdr.Name, tr, fs.FileMode(hdr.Mode).Perm())
		case tar.TypeSymlink:
			err = f.Link(hdr.Name, hdr.Linkname)
		default:
			err = f.skip(hdr.Size)
		}
		if err != nil {
			return err
		}
	}
}

func extractZip(archive, dst string, limits Limits) error {
	r, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer r.Close() //nolint:errcheck // read-only
	return Unpack(dst, limits, func(f *Folder) error {
		for _, e := range r.File {
			if err := unpackZipEntry(e, f); err != nil {
				return err
			}
		}
		return nil
	})
}

func unpackZipEntry(e *zip.File, f *Folder) error {
	if e.FileInfo().IsDir() {
		return f.Dir(e.Name)
	}
	rc, err := e.Open()
	if err != nil {
		return err
	}
	err = f.File(e.Name, rc, e.Mode().Perm()|0o600)
	return errors.Join(err, rc.Close())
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

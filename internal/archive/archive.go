// Package archive unpacks .tar.gz and .zip archives safely: an entry that
// would land outside the destination, through its name or through symlinks, is
// refused rather than written, and so is an archive that unpacks to more than
// DefaultLimits.
package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Joh221105/cubby/internal/snapshot"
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
		execs, err := unpackTar(tar.NewReader(gz), f)
		if err != nil || hasExecBits || len(execs) == 0 {
			return err
		}
		return recordExecs(f, dst, execs)
	})
}

// hasExecBits is whether this OS's files say if they are executable.
var hasExecBits = runtime.GOOS != "windows"

// recordExecs leaves a snapshot record of the archive's executables in its
// top folder, for an OS that can't mark the files themselves, so an app has
// the same hash on every OS and exports with its executables.
func recordExecs(f *Folder, dst string, execs []snapshot.File) error {
	top, err := OnlyChild(dst)
	if err != nil {
		return err
	}
	// Links don't exist yet, but callers will see them: one beside the only
	// folder means it isn't the top.
	for _, l := range f.links {
		if path.Dir(l.name) == "." {
			top = dst
		}
	}
	prefix, err := filepath.Rel(dst, top)
	if err != nil {
		return err
	}
	for i := range execs {
		execs[i].Path = strings.TrimPrefix(execs[i].Path, prefix+"/")
	}
	record, err := snapshot.EncodeIndex(snapshot.Snapshot{Hash: snapshot.Digest(execs), Files: execs})
	if err != nil {
		return err
	}
	return f.File(path.Join(prefix, snapshot.IndexPath), bytes.NewReader(record), 0o644)
}

// inCubbyFolder reports whether an entry is in the .cubby folder at the
// archive's root, or of the folder wrapping its contents.
func inCubbyFolder(name string) bool {
	name = path.Clean(strings.ReplaceAll(name, `\`, "/"))
	_, unwrapped, _ := strings.Cut(name, "/")
	return snapshot.Reserved(name) || snapshot.Reserved(unwrapped)
}

// unpackTar unpacks a tar stream into f and returns the executables in it.
func unpackTar(tr *tar.Reader, f *Folder) ([]snapshot.File, error) {
	var execs []snapshot.File
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return execs, nil
		}
		if err != nil {
			return nil, err
		}
		if !hasExecBits && inCubbyFolder(hdr.Name) {
			// Copy would believe the archive's own record, and never copies
			// this folder anyway.
			if err := f.skip(hdr.Size); err != nil {
				return nil, err
			}
			continue
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			err = f.Dir(hdr.Name)
		case tar.TypeReg:
			perm := fs.FileMode(hdr.Mode).Perm()
			if perm&0o111 == 0 {
				err = f.File(hdr.Name, tr, perm)
				break
			}
			sum := sha256.New()
			err = f.File(hdr.Name, io.TeeReader(tr, sum), perm)
			execs = append(execs, snapshot.File{Path: path.Clean(hdr.Name), Kind: snapshot.KindExec,
				SHA256: hex.EncodeToString(sum.Sum(nil))})
		case tar.TypeSymlink:
			err = f.Link(hdr.Name, hdr.Linkname)
		default:
			err = f.skip(hdr.Size)
		}
		if err != nil {
			return nil, err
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

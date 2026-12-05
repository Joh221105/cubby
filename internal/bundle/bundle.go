// Package bundle reads and writes .cubby files: one app version in a single
// file, for sharing without GitHub.
//
// A .cubby file is a zip holding cubby.json (the app's ID, name, and version,
// and every file with its SHA-256) and the files themselves under files/.
// Reading checks every file against that list and refuses anything else in
// the zip, so what installs is exactly what the list describes. Files aren't
// signed yet: the list proves the file is intact, not who made it.
package bundle

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/Joh221105/cubby/internal/archive"
	"github.com/Joh221105/cubby/internal/snapshot"
)

// Ext is the .cubby file extension.
const Ext = ".cubby"

// Format is the version of the file layout this package writes and reads.
const Format = 1

const (
	headerName = "cubby.json"
	filesDir   = "files/"
)

// ErrNotABundle means the file isn't a .cubby file Cubby can read.
var ErrNotABundle = errors.New("not a .cubby file")

// Header describes a bundle's app and lists its files.
type Header struct {
	Format  int    `json:"format"`
	AppID   string `json:"appId"`
	Name    string `json:"name"`
	Version string `json:"version"`
	// Hash and Files are the version's snapshot: Hash is the digest of Files,
	// and is the same content hash the app has in the sharer's library.
	Hash  string          `json:"hash"`
	Files []snapshot.File `json:"files"`
}

// Write writes a bundle of the files in dir that h lists.
func Write(w io.Writer, dir string, h Header) (err error) {
	h.Format = Format
	if h.Hash != snapshot.Digest(h.Files) {
		return errors.New("the file list doesn't match its hash")
	}
	for _, f := range h.Files { // what Read would refuse
		switch {
		case strings.Contains(f.Path, `\`):
			return fmt.Errorf(`%s can't be shared: its name has a backslash, which Windows takes for a folder; rename it`, f.Path)
		case f.Kind == snapshot.KindLink && strings.Contains(f.Target, `\`):
			return fmt.Errorf(`%s can't be shared: it links to %s, whose backslash Windows takes for a folder; rename that`, f.Path, f.Target)
		}
	}
	zw := zip.NewWriter(w)
	defer func() { err = errors.Join(err, zw.Close()) }()

	header, err := json.MarshalIndent(h, "", "  ")
	if err != nil {
		return err
	}
	hw, err := zw.Create(headerName)
	if err != nil {
		return err
	}
	if _, err := hw.Write(header); err != nil {
		return err
	}
	for _, f := range h.Files {
		if f.Kind == snapshot.KindLink {
			continue // links are recreated from the header
		}
		if err := addFile(zw, filepath.Join(dir, filepath.FromSlash(f.Path)), f); err != nil {
			return err
		}
	}
	return nil
}

func addFile(zw *zip.Writer, src string, f snapshot.File) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close() //nolint:errcheck // read-only

	fh := &zip.FileHeader{Name: filesDir + f.Path, Method: zip.Deflate}
	fh.SetMode(0o644)
	if f.Kind == snapshot.KindExec {
		fh.SetMode(0o755)
	}
	out, err := zw.CreateHeader(fh)
	if err != nil {
		return err
	}
	sum := sha256.New()
	if _, err := io.Copy(io.MultiWriter(out, sum), in); err != nil {
		return err
	}
	if hex.EncodeToString(sum.Sum(nil)) != f.SHA256 {
		return fmt.Errorf("%s changed since it was installed", f.Path)
	}
	return nil
}

// Read checks the bundle at path and unpacks its files into dst, which must
// not exist yet. It returns the bundle's header.
func Read(path, dst string) (Header, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return Header{}, fmt.Errorf("%w: %w", ErrNotABundle, err)
	}
	defer zr.Close() //nolint:errcheck // read-only

	h, entries, err := readHeader(&zr.Reader)
	if err != nil {
		return Header{}, err
	}
	err = archive.Unpack(dst, archive.DefaultLimits, func(folder *archive.Folder) error {
		for _, f := range h.Files {
			if f.Kind == snapshot.KindLink {
				if err := folder.Link(f.Path, f.Target); err != nil {
					return err
				}
			} else if err := extract(entries[f.Path], folder, f); err != nil {
				return err
			}
		}
		// Copying these files keeps their hash on Windows too, where the
		// files alone don't say which are executable.
		record, err := snapshot.EncodeIndex(snapshot.Snapshot{Hash: h.Hash, Files: h.Files})
		if err != nil {
			return err
		}
		return folder.File(snapshot.IndexPath, bytes.NewReader(record), 0o644)
	})
	if err != nil {
		return Header{}, fmt.Errorf("unpacking this .cubby file: %w", err)
	}
	return h, nil
}

// readHeader reads and checks the header, and matches each listed file to
// its zip entry. Entries the header doesn't list are refused.
func readHeader(zr *zip.Reader) (Header, map[string]*zip.File, error) {
	entries := make(map[string]*zip.File, len(zr.File))
	var headerFile *zip.File
	for _, e := range zr.File {
		switch {
		case e.Name == headerName:
			headerFile = e
		case strings.HasSuffix(e.Name, "/"):
			// Folders are implied by the files in them.
		case strings.HasPrefix(e.Name, filesDir):
			entries[strings.TrimPrefix(e.Name, filesDir)] = e
		default:
			return Header{}, nil, fmt.Errorf("%w: unexpected entry %s", ErrNotABundle, e.Name)
		}
	}
	if headerFile == nil {
		return Header{}, nil, fmt.Errorf("%w: it has no %s", ErrNotABundle, headerName)
	}
	rc, err := headerFile.Open()
	if err != nil {
		return Header{}, nil, err
	}
	defer rc.Close() //nolint:errcheck // read-only
	var h Header
	if err := json.NewDecoder(io.LimitReader(rc, 64<<20)).Decode(&h); err != nil {
		return Header{}, nil, fmt.Errorf("%w: %s is unreadable: %w", ErrNotABundle, headerName, err)
	}
	if h.Format != Format {
		return Header{}, nil, fmt.Errorf("this .cubby file needs a newer version of Cubby (format %d)", h.Format)
	}
	if h.Hash != snapshot.Digest(h.Files) {
		return Header{}, nil, fmt.Errorf("%w: its file list doesn't match its hash", ErrNotABundle)
	}

	listed := make(map[string]bool, len(h.Files))
	for _, f := range h.Files {
		if err := checkPath(f); err != nil {
			return Header{}, nil, err
		}
		if listed[f.Path] {
			return Header{}, nil, fmt.Errorf("%w: %s is listed twice", ErrNotABundle, f.Path)
		}
		listed[f.Path] = true
		if _, ok := entries[f.Path]; !ok && f.Kind != snapshot.KindLink {
			return Header{}, nil, fmt.Errorf("%w: %s is missing", ErrNotABundle, f.Path)
		}
	}
	for name := range entries {
		if !listed[name] {
			return Header{}, nil, fmt.Errorf("%w: %s isn't in its file list", ErrNotABundle, name)
		}
	}
	return h, entries, nil
}

// checkPath refuses paths and links that would reach outside the app.
func checkPath(f snapshot.File) error {
	// A backslash is a separator on Windows, so the app would install
	// differently there than its hash says.
	if f.Path == "." || !filepath.IsLocal(filepath.FromSlash(f.Path)) || path.Clean(f.Path) != f.Path ||
		strings.Contains(f.Path, `\`) || snapshot.Reserved(f.Path) {
		return fmt.Errorf("%w: unsafe path %q", ErrNotABundle, f.Path)
	}
	switch f.Kind {
	case snapshot.KindFile, snapshot.KindExec:
		return nil
	case snapshot.KindLink:
		if !snapshot.InsideRoot(f.Path, f.Target) || strings.Contains(f.Target, `\`) {
			return fmt.Errorf("%w: %s links outside the app", ErrNotABundle, f.Path)
		}
		return nil
	}
	return fmt.Errorf("%w: %s has unknown kind %q", ErrNotABundle, f.Path, f.Kind)
}

// extract writes one file into folder, checking its hash.
func extract(e *zip.File, folder *archive.Folder, f snapshot.File) error {
	rc, err := e.Open()
	if err != nil {
		return err
	}
	defer rc.Close() //nolint:errcheck // read-only

	perm := os.FileMode(0o644)
	if f.Kind == snapshot.KindExec {
		perm = 0o755
	}
	sum := sha256.New()
	if err := folder.File(f.Path, io.TeeReader(rc, sum), perm); err != nil {
		return err
	}
	if hex.EncodeToString(sum.Sum(nil)) != f.SHA256 {
		return fmt.Errorf("%s is damaged or was changed", f.Path)
	}
	return nil
}

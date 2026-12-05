package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"
	ghupdate "github.com/wailsapp/wails/v3/pkg/updater/providers/github"

	"github.com/Joh221105/cubby/internal/updatesig"
)

// fakeReleases serves one release of releasesRepo the way GitHub does: the
// API lists its assets, and files download from the web host.
type fakeReleases struct {
	tag     string
	files   map[string][]byte // asset name -> contents
	noSig   bool
	noSums  bool
	server  *httptest.Server
	sigKey  ed25519.PrivateKey
	pub     ed25519.PublicKey
	archive string
	// signedAs, when set, is the version and archive name the signature was
	// really made for, as when an old archive is attached to a newer tag.
	signedAs [2]string
}

func newFakeReleases(t *testing.T, tag string) (*fakeReleases, ed25519.PublicKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeReleases{tag: tag, sigKey: priv, pub: pub, archive: "Cubby-" + strings.TrimPrefix(tag, "v") + "-macos-universal-update.zip"}
	f.files = map[string][]byte{
		f.archive: []byte("Cubby.app, zipped"),
		"Cubby-" + strings.TrimPrefix(tag, "v") + "-macos-universal.dmg": []byte("disk image"),
	}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f, pub
}

func (f *fakeReleases) serve(w http.ResponseWriter, r *http.Request) {
	sum := sha256.Sum256(f.files[f.archive])
	files := map[string][]byte{}
	for name, b := range f.files {
		files[name] = b
	}
	if !f.noSums {
		files["SHA256SUMS"] = []byte(hex.EncodeToString(sum[:]) + "  " + f.archive + "\n")
	}
	switch {
	case r.URL.Path == "/api/repos/"+releasesRepo+"/releases/latest":
		var assets []map[string]any
		for name, b := range files {
			assets = append(assets, map[string]any{"name": name, "size": len(b), "url": f.server.URL + "/asset/" + name})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": f.tag, "body": "What's new", "assets": assets})
	case strings.HasPrefix(r.URL.Path, "/asset/"):
		_, _ = w.Write(files[strings.TrimPrefix(r.URL.Path, "/asset/")])
	case r.URL.Path == fmt.Sprintf("/%s/releases/download/%s/%s.sig", releasesRepo, f.tag, f.archive) && !f.noSig:
		version, archive := strings.TrimPrefix(f.tag, "v"), f.archive
		if f.signedAs[0] != "" {
			version, archive = f.signedAs[0], f.signedAs[1]
		}
		_, _ = w.Write(updatesig.Sign(f.sigKey, version, archive, sum[:]))
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeReleases) provider(t *testing.T) *signedReleases {
	t.Helper()
	return f.providerPinning(t, f.pub)
}

func (f *fakeReleases) providerPinning(t *testing.T, key []byte) *signedReleases {
	t.Helper()
	p, err := newSignedReleases(releasesRepo, f.server.URL+"/api", f.server.URL, f.server.Client(), key)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

var onMac = updater.CheckRequest{CurrentVersion: "0.1.0", Platform: "darwin", Arch: "arm64"}

func TestSignedReleaseCarriesItsSignature(t *testing.T) {
	f, pub := newFakeReleases(t, "v0.2.0")
	release, err := f.provider(t).Check(context.Background(), onMac)
	if err != nil {
		t.Fatal(err)
	}
	if release == nil || release.Version != "0.2.0" || release.Artifact.Filename != f.archive {
		t.Fatalf("release = %+v", release)
	}
	v := release.Verification
	sum := sha256.Sum256(f.files[f.archive])
	if v.DigestAlgo != "sha256" || string(v.Digest) != string(sum[:]) {
		t.Errorf("digest = %s %x, want sha256 %x", v.DigestAlgo, v.Digest, sum)
	}
	if v.SignatureAlgo != updatesig.Algo || !ed25519.Verify(pub, sum[:], v.Signature) {
		t.Errorf("signature %s %x doesn't verify", v.SignatureAlgo, v.Signature)
	}
}

func TestUnsignedOrUnchecksummedReleasesAreRefused(t *testing.T) {
	f, _ := newFakeReleases(t, "v0.2.0")
	f.noSig = true
	if _, err := f.provider(t).Check(context.Background(), onMac); err == nil || !strings.Contains(err.Error(), "signature") {
		t.Errorf("without a signature: err = %v", err)
	}
	f.noSig, f.noSums = false, true
	if _, err := f.provider(t).Check(context.Background(), onMac); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Errorf("without SHA256SUMS: err = %v", err)
	}
}

// A genuine old archive attached to a newer tag would downgrade every Cubby
// that took it.
func TestOldArchiveUnderNewTagIsRefused(t *testing.T) {
	f, _ := newFakeReleases(t, "v9.9.9")
	f.signedAs = [2]string{"1.0.0", "Cubby-1.0.0-macos-universal-update.zip"}
	_, err := f.provider(t).Check(context.Background(), onMac)
	if err == nil || !strings.Contains(err.Error(), "wasn't signed as") {
		t.Fatalf("err = %v, want a refusal", err)
	}
}

func TestNoUpdateWhenCurrent(t *testing.T) {
	f, _ := newFakeReleases(t, "v0.1.0")
	release, err := f.provider(t).Check(context.Background(), onMac)
	if err != nil || release != nil {
		t.Fatalf("Check = %+v, %v; want nothing", release, err)
	}
}

func TestMatchUpdateArchive(t *testing.T) {
	assets := []ghupdate.ReleaseAsset{
		{Name: "Cubby-1.2.0-macos-universal.dmg"},
		{Name: "Cubby-1.2.0-windows-amd64-installer.exe"},
		{Name: "cubby-cli-1.2.0-macos-universal.tar.gz"},
		{Name: "Cubby-1.2.0-macos-universal-update.zip"},
		{Name: "Cubby-1.2.0-macos-universal-update.zip.sig"},
		{Name: "Cubby-1.2.0-windows-amd64-update.zip"},
	}
	for _, tc := range []struct {
		goos, goarch string
		want         int
	}{
		{"darwin", "arm64", 3},
		{"darwin", "amd64", 3},
		{"windows", "amd64", 5},
		{"windows", "arm64", -1},
		{"linux", "amd64", -1},
	} {
		if got := matchUpdateArchive(updater.CheckRequest{Platform: tc.goos, Arch: tc.goarch}, assets); got != tc.want {
			t.Errorf("%s/%s: got %d, want %d", tc.goos, tc.goarch, got, tc.want)
		}
	}
}

type fakeInstaller struct {
	calls      []string
	restartErr error
	withdrawn  bool
}

func (f *fakeInstaller) Check(context.Context) (*updater.Release, error) {
	f.calls = append(f.calls, "check")
	if f.withdrawn {
		return nil, nil
	}
	return &updater.Release{Version: "0.2.0", Notes: "What's new"}, nil
}

// canInstall makes installBlocker say yes for the length of a test.
func canInstall(t *testing.T) {
	t.Helper()
	saved := installBlocker
	installBlocker = func() string { return "" }
	t.Cleanup(func() { installBlocker = saved })
}

func (f *fakeInstaller) DownloadAndInstall(context.Context) error {
	f.calls = append(f.calls, "download")
	return nil
}

func (f *fakeInstaller) Restart(context.Context) error {
	f.calls = append(f.calls, "restart")
	return f.restartErr
}

func TestInstallRestartsWithoutAskingAgain(t *testing.T) {
	canInstall(t)
	installer := &fakeInstaller{}
	s := &SelfUpdateService{library: &LibraryService{}, installer: installer}
	if err := s.Install(context.Background()); err == nil {
		t.Fatal("Install with nothing found succeeded")
	}
	if err := s.check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := s.Status().Available; got == nil || got.Version != "0.2.0" {
		t.Fatalf("Available = %+v", got)
	}
	if err := s.Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(installer.calls, ","); got != "check,download,restart" {
		t.Errorf("calls = %s", got)
	}
	if !s.library.quitting.Load() {
		t.Error("quitting isn't set, so Cubby would ask about running apps again")
	}
}

func TestInstallThatCantRestartKeepsAsking(t *testing.T) {
	canInstall(t)
	installer := &fakeInstaller{restartErr: errors.New("no helper")}
	s := &SelfUpdateService{library: &LibraryService{}, installer: installer}
	_ = s.check(context.Background())
	if err := s.Install(context.Background()); err == nil {
		t.Fatal("Install succeeded")
	}
	if s.library.quitting.Load() {
		t.Error("quitting stayed set after a failed restart")
	}
}

func TestWithdrawnUpdateIsNoLongerOffered(t *testing.T) {
	installer := &fakeInstaller{}
	s := &SelfUpdateService{installer: installer}
	_ = s.check(context.Background())
	installer.withdrawn = true
	if err := s.check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := s.Status().Available; got != nil {
		t.Errorf("Available = %+v after the release was withdrawn", got)
	}
}

func TestInstallSaysWhyItCant(t *testing.T) {
	saved := installBlocker
	installBlocker = func() string { return "Cubby can't write to /Applications" }
	t.Cleanup(func() { installBlocker = saved })
	installer := &fakeInstaller{}
	s := &SelfUpdateService{installer: installer}
	_ = s.check(context.Background())
	if got := s.Status().Blocked; got == "" {
		t.Error("Status doesn't say why the update can't install")
	}
	if err := s.Install(context.Background()); err == nil || !strings.Contains(err.Error(), "can't write") {
		t.Errorf("Install = %v", err)
	}
	if strings.Contains(strings.Join(installer.calls, ","), "download") {
		t.Error("it downloaded an update it can't install")
	}
}

func TestBlockerFor(t *testing.T) {
	dir := t.TempDir()
	if got := blockerFor(filepath.Join(dir, "Cubby.app")); got != "" {
		t.Errorf("a writable folder: %q", got)
	}
	if got := blockerFor("/private/var/folders/x/AppTranslocation/ABC/d/Cubby.app"); !strings.Contains(got, "temporary copy") {
		t.Errorf("a translocated app: %q", got)
	}
	if runtime.GOOS != "windows" && os.Getuid() != 0 {
		locked := filepath.Join(dir, "locked")
		if err := os.Mkdir(locked, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
		if got := blockerFor(filepath.Join(locked, "Cubby.app")); !strings.Contains(got, "can't write") {
			t.Errorf("a read-only folder: %q", got)
		}
	}
	if got := installTarget(filepath.FromSlash("/Applications/Cubby.app/Contents/MacOS/Cubby")); got != filepath.FromSlash("/Applications/Cubby.app") {
		t.Errorf("installTarget = %q", got)
	}
}

func TestBuildsWithoutAVersionDontUpdate(t *testing.T) {
	s := &SelfUpdateService{}
	if err := s.ServiceStartup(context.Background(), application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	if s.Status().Enabled {
		t.Error("a build without a version offers updates")
	}
}

// updaterHost stands in for the Wails application around the real updater.
type updaterHost struct{}

func (updaterHost) Emit(string, ...any) bool                              { return true }
func (updaterHost) OnEvent(string, func(any)) func()                      { return func() {} }
func (updaterHost) OpenWindow(updater.WindowOptions) updater.WindowHandle { return nil }
func (updaterHost) Quit()                                                 {}

// updateArchive zips what a release ships for this platform: Cubby.app on
// macOS, Cubby.exe on Windows.
func updateArchive(t *testing.T) (name string, contents []byte) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(path string, mode os.FileMode, body string) {
		h := &zip.FileHeader{Name: path, Method: zip.Deflate}
		h.SetMode(mode)
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	switch runtime.GOOS {
	case "darwin":
		add("Cubby.app/Contents/Info.plist", 0o644, `<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleExecutable</key><string>Cubby</string></dict></plist>`)
		add("Cubby.app/Contents/MacOS/Cubby", 0o755, "#!/bin/sh\n")
		name = "Cubby-0.2.0-macos-universal-update.zip"
	case "windows":
		add("Cubby.exe", 0o755, "MZ not really")
		name = "Cubby-0.2.0-windows-" + runtime.GOARCH + "-update.zip"
	default:
		t.Skip("Cubby updates itself on macOS and Windows only")
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return name, buf.Bytes()
}

// The real updater accepts what signedReleases provides, signed with the
// pinned key, and refuses the same archive signed with any other key.
func TestUpdaterVerifiesAndStagesSignedRelease(t *testing.T) {
	name, contents := updateArchive(t)
	for _, tc := range []struct {
		name   string
		pinned func(signer ed25519.PublicKey) []byte
		ok     bool
	}{
		{"pinned key", func(signer ed25519.PublicKey) []byte { return signer }, true},
		{"another key", func(ed25519.PublicKey) []byte { other, _, _ := ed25519.GenerateKey(rand.Reader); return other }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, signer := newFakeReleases(t, "v0.2.0")
			f.archive = name
			f.files = map[string][]byte{name: contents}
			pinned := tc.pinned(signer)
			u := updater.New(updaterHost{})
			err := u.Init(updater.Config{
				CurrentVersion: "0.1.0",
				Providers:      []updater.Provider{f.providerPinning(t, pinned)},
				PublicKey:      pinned,
				Window:         updater.WindowNone,
			})
			if err != nil {
				t.Fatal(err)
			}
			release, err := u.Check(context.Background())
			if err == nil && release == nil {
				t.Fatal("Check found nothing")
			}
			if err == nil {
				err = u.DownloadAndInstall(context.Background())
			}
			if tc.ok {
				if err != nil {
					t.Fatalf("DownloadAndInstall: %v", err)
				}
				want := map[string]string{"darwin": "Cubby.app", "windows": "Cubby.exe"}[runtime.GOOS]
				if got := filepath.Base(u.DownloadedPath()); got != want {
					t.Errorf("staged %q, want %q", u.DownloadedPath(), want)
				}
			} else if err == nil || !strings.Contains(err.Error(), "signature") {
				t.Fatalf("an update signed with another key: err = %v, want a signature error", err)
			}
		})
	}
}

func TestCanceledDownloadDoesntRestart(t *testing.T) {
	canInstall(t)
	installer := &fakeInstaller{}
	s := &SelfUpdateService{library: &LibraryService{}, installer: installer}
	_ = s.check(context.Background())
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // as when the user presses Cancel while it downloads
	if err := s.Install(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Install = %v, want context.Canceled", err)
	}
	if strings.Contains(strings.Join(installer.calls, ","), "restart") || s.library.quitting.Load() {
		t.Errorf("a canceled update went on to restart: calls %v", installer.calls)
	}
}

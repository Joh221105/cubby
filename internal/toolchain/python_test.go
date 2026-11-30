package toolchain

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeUVEnv makes this test binary act as uv, in a folder where fakeUV put
// it. It names the file to append each command line to.
const fakeUVEnv = "CUBBY_TEST_FAKE_UV"

func TestMain(m *testing.M) {
	if log := os.Getenv(fakeUVEnv); log != "" && strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe") == "uv" {
		os.Exit(actAsUV(log, os.Args[1:]))
	}
	os.Exit(m.Run())
}

// actAsUV does what Cubby relies on uv for. Like uv 0.13.7, "venv" won't
// touch a folder that exists, and --clear only replaces a finished venv.
func actAsUV(log string, args []string) int {
	f, err := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err == nil {
		_, err = fmt.Fprintln(f, strings.Join(args, " "))
	}
	if err != nil {
		return fail(err.Error())
	}
	_ = f.Close()
	// Build backends that install dependencies run in uv's environment.
	if os.Getenv("CUBBY_GITHUB_TOKEN") != "" {
		return fail("uv can read Cubby's GitHub token")
	}

	if os.Getenv("FAKE_UV_FAILS") == args[0] {
		return fail("no network")
	}
	switch {
	case args[0] == "python" && args[1] == "find":
		fmt.Println(filepath.Join(os.Getenv("UV_PYTHON_INSTALL_DIR"), args[2], "bin", "python"))
	case args[0] == "venv":
		dir := args[len(args)-1]
		_, dirErr := os.Stat(dir)
		_, cfgErr := os.Stat(filepath.Join(dir, "pyvenv.cfg"))
		switch {
		case dirErr == nil && !slices.Contains(args, "--clear"):
			return fail("A virtual environment already exists at: " + dir)
		case dirErr == nil && cfgErr != nil:
			return fail("uv will not clear a directory that is not a virtual environment")
		}
		if err := os.RemoveAll(dir); err != nil {
			return fail(err.Error())
		}
		if err := os.MkdirAll(VenvBin(dir), 0o755); err != nil {
			return fail(err.Error())
		}
		for _, file := range []string{filepath.Join(dir, "pyvenv.cfg"), VenvPython(dir)} {
			if err := os.WriteFile(file, nil, 0o755); err != nil {
				return fail(err.Error())
			}
		}
	}
	return 0
}

func fail(msg string) int {
	fmt.Fprintln(os.Stderr, "error:", msg)
	return 2
}

// fakeUV installs this test binary as m's uv and returns a function listing
// the commands it was run with.
func fakeUV(t *testing.T, m *Manager) func() []string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(m.dir, "uv", UVVersion, exe("uv"))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if os.Link(self, path) != nil { // on another volume
		data, err := os.ReadFile(self)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	log := filepath.Join(t.TempDir(), "uv.log")
	t.Setenv(fakeUVEnv, log)
	t.Setenv("GORACE", "atexit_sleep_ms=0") // or each fake uv takes a second to exit under -race
	return func() []string {
		data, _ := os.ReadFile(log) // not run yet is fine
		return strings.Split(strings.TrimSpace(string(data)), "\n")
	}
}

func TestPython(t *testing.T) {
	m := New(t.TempDir())
	commands := fakeUV(t, m)
	tc, err := m.Python(context.Background(), "3.12", io.Discard)
	want := Toolchain{Kind: "python", Version: "3.12", BinDir: filepath.Join(m.dir, "python", "3.12", "bin")}
	if err != nil || tc != want {
		t.Errorf("Python() = %+v, %v; want %+v", tc, err, want)
	}
	if got := commands(); !slices.Equal(got, []string{"python install 3.12", "python find 3.12"}) {
		t.Errorf("ran %q", got)
	}
}

// Installing dependencies runs their build scripts, which mustn't see
// Cubby's GitHub token.
func TestUVDoesntSeeTheGitHubToken(t *testing.T) {
	ctx := context.Background()
	m := New(t.TempDir())
	fakeUV(t, m)
	t.Setenv("CUBBY_GITHUB_TOKEN", "s3cret")
	venv := filepath.Join(t.TempDir(), ".venv")
	var log bytes.Buffer
	if _, err := m.Python(ctx, "3.12", &log); err != nil {
		t.Errorf("Python() = %v, log:\n%s", err, log.String())
	}
	if err := m.CreateVenv(ctx, "3.12", venv, &log); err != nil {
		t.Errorf("CreateVenv() = %v, log:\n%s", err, log.String())
	}
	if err := m.InstallRequirements(ctx, venv, "requirements.txt", &log); err != nil {
		t.Errorf("InstallRequirements() = %v, log:\n%s", err, log.String())
	}
}

func TestPythonThatWontInstall(t *testing.T) {
	m := New(t.TempDir())
	fakeUV(t, m)
	t.Setenv("FAKE_UV_FAILS", "python")
	var log bytes.Buffer
	if _, err := m.Python(context.Background(), "3.12", &log); err == nil || !strings.Contains(log.String(), "no network") {
		t.Errorf("Python() = %v, log:\n%s", err, log.String())
	}
	if err := m.CreateVenv(context.Background(), "3.12", filepath.Join(t.TempDir(), ".venv"), &log); err == nil {
		t.Error("CreateVenv() succeeded without Python")
	}
}

// Setup builds the venv first, so any later failure leaves one behind for
// the retry to find.
func TestCreatingAVenvAgainAfterSetupFailed(t *testing.T) {
	ctx := context.Background()
	m := New(t.TempDir())
	fakeUV(t, m)
	venv := filepath.Join(t.TempDir(), ".venv")
	var log bytes.Buffer
	create := func(when string) {
		t.Helper()
		log.Reset()
		if err := m.CreateVenv(ctx, "3.12", venv, &log); err != nil {
			t.Errorf("CreateVenv() %s: %v\n%s", when, err, log.String())
		}
	}

	create("the first time")
	t.Setenv("FAKE_UV_FAILS", "pip")
	if err := m.InstallRequirements(ctx, venv, "requirements.txt", &log); err == nil {
		t.Fatal("InstallRequirements() succeeded")
	}
	leftover := filepath.Join(venv, "half-installed")
	if err := os.WriteFile(leftover, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	create("over a finished venv")
	if _, err := os.Stat(leftover); err == nil {
		t.Error("the failed install's files are still there")
	}

	// Stopped before uv wrote pyvenv.cfg, uv doesn't take it for a venv.
	if err := os.Remove(filepath.Join(venv, "pyvenv.cfg")); err != nil {
		t.Fatal(err)
	}
	create("over a half-made venv")
	if _, err := os.Stat(VenvPython(venv)); err != nil {
		t.Error(err)
	}
}

// A retry that can't get Python keeps the venv there is.
func TestCreatingAVenvWithoutPythonKeepsTheOldOne(t *testing.T) {
	ctx := context.Background()
	m := New(t.TempDir())
	fakeUV(t, m)
	venv := filepath.Join(t.TempDir(), ".venv")
	if err := m.CreateVenv(ctx, "3.12", venv, io.Discard); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_UV_FAILS", "python")
	if err := m.CreateVenv(ctx, "3.12", venv, io.Discard); err == nil {
		t.Fatal("CreateVenv() succeeded")
	}
	if _, err := os.Stat(VenvPython(venv)); err != nil {
		t.Error("the old venv is gone")
	}
}

func TestInstallRequirements(t *testing.T) {
	m := New(t.TempDir())
	commands := fakeUV(t, m)
	var log bytes.Buffer
	if err := m.InstallRequirements(context.Background(), "v", filepath.Join("app", "requirements.txt"), &log); err != nil {
		t.Fatal(err)
	}
	want := "pip install --python " + VenvPython("v") + " -r " + filepath.Join("app", "requirements.txt")
	if got := commands(); !slices.Equal(got, []string{want}) {
		t.Errorf("ran %q, want %q", got, want)
	}
	if !strings.Contains(log.String(), "Installing dependencies from requirements.txt") {
		t.Errorf("log = %q", log.String())
	}
}

// uv puts Pythons on the user's PATH and in the Windows registry by default.
func TestPythonsStayInsideCubby(t *testing.T) {
	env := New("toolchains").Env()
	for _, want := range []string{"UV_PYTHON_INSTALL_BIN=0", "UV_PYTHON_INSTALL_REGISTRY=0", "UV_PYTHON_PREFERENCE=only-managed"} {
		if !slices.Contains(env, want) {
			t.Errorf("Env() = %q, without %s", env, want)
		}
	}
}

// The checksums published beside uv can be replaced along with it, so the
// pinned one is what counts.
func TestUVRefusesAReplacedRelease(t *testing.T) {
	release := newFakeUVRelease(t)
	m := New(t.TempDir())
	m.UVReleases = release.URL
	_, err := m.uv(context.Background(), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Errorf("uv() = %v, want a checksum mismatch", err)
	}
	if _, err := os.Stat(filepath.Join(m.dir, "uv", UVVersion)); err == nil {
		t.Error("a replaced uv was installed")
	}
}

func TestUVIsInstalledOnce(t *testing.T) {
	ctx := context.Background()
	release := newFakeUVRelease(t)
	m := New(t.TempDir())
	m.UVReleases = release.URL
	m.uvSums = map[string]string{release.file: release.sum}
	path, err := m.uv(ctx, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "not uv" {
		t.Errorf("%s holds %q, %v", path, data, err)
	}
	if left, _ := filepath.Glob(filepath.Join(m.dir, "uv", ".*")); len(left) != 0 {
		t.Errorf("left behind %v", left)
	}
	release.Close()
	if again, err := m.uv(ctx, io.Discard); err != nil || again != path {
		t.Errorf("uv() offline = %q, %v; want the installed one", again, err)
	}
}

func TestUVThatCantBeDownloaded(t *testing.T) {
	release := newFakeUVRelease(t)
	m := New(t.TempDir())
	m.UVReleases = release.URL + "/missing"
	if _, err := m.uv(context.Background(), io.Discard); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("uv() = %v, want a 404", err)
	}
	m.uvSums = nil
	if _, err := m.uv(context.Background(), io.Discard); err == nil || !strings.Contains(err.Error(), "no pinned checksum") {
		t.Errorf("uv() without a pin = %v", err)
	}
	// Nothing that needs uv works without it.
	if err := m.InstallRequirements(context.Background(), "v", "requirements.txt", io.Discard); err == nil {
		t.Error("InstallRequirements() succeeded without uv")
	}
}

func TestUVIsPinnedForEveryPlatformCubbySupports(t *testing.T) {
	for _, file := range []string{"uv-aarch64-apple-darwin.tar.gz", "uv-x86_64-apple-darwin.tar.gz",
		"uv-aarch64-pc-windows-msvc.zip", "uv-x86_64-pc-windows-msvc.zip"} {
		if sum, err := hex.DecodeString(uvSums[file]); err != nil || len(sum) != sha256.Size {
			t.Errorf("%s has no pinned SHA-256", file)
		}
	}
}

// fakeUVRelease serves an archive with a made-up uv, and checksums for it.
type fakeUVRelease struct {
	*httptest.Server
	file string
	sum  string
}

func newFakeUVRelease(t *testing.T) *fakeUVRelease {
	t.Helper()
	file, err := uvArchive()
	if err != nil {
		t.Skip(err)
	}
	path := filepath.Join(t.TempDir(), file)
	if strings.HasSuffix(file, ".zip") {
		writeZip(t, path, map[string]string{"uv.exe": "not uv"}) // Windows archives have no top folder
	} else {
		writeTarGz(t, path, map[string]string{strings.TrimSuffix(file, ".tar.gz") + "/uv": "not uv"})
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	r := &fakeUVRelease{file: file, sum: hex.EncodeToString(sum[:])}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/" + UVVersion + "/" + file:
			_, _ = w.Write(data)
		case "/" + UVVersion + "/" + file + ".sha256":
			_, _ = fmt.Fprintf(w, "%s  %s\n", r.sum, file)
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(r.Close)
	return r
}

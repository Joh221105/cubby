package toolchain

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestNodeInstallsTheNewestReleaseOfAMajorVersion(t *testing.T) {
	ctx := context.Background()
	dist := newFakeDist(t)
	m := New(t.TempDir())
	m.NodeDist = dist.URL

	tc, err := m.Node(ctx, "24", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if tc.Version != "24.22.2" {
		t.Errorf("Version = %q, want 24.22.2 (newest stable 24.x)", tc.Version)
	}
	if _, err := os.Stat(filepath.Join(tc.BinDir, exe("node"))); err != nil {
		t.Errorf("node isn't in BinDir: %v", err)
	}

	// Once cached, Node works without the network.
	dist.Close()
	again, err := m.Node(ctx, "24", io.Discard)
	if err != nil || again != tc {
		t.Errorf("cached Node() = %+v, %v; want %+v offline", again, err, tc)
	}
}

func TestNodeRefusesATamperedDownload(t *testing.T) {
	dist := newFakeDist(t)
	dist.tamper = true
	m := New(t.TempDir())
	m.NodeDist = dist.URL

	_, err := m.Node(context.Background(), "24", io.Discard)
	if err == nil || !strings.Contains(err.Error(), "doesn't match its published checksum") {
		t.Fatalf("Node() error = %v, want a checksum mismatch", err)
	}
	if _, ok := newestInstalled(filepath.Join(m.dir, "node"), "24"); ok {
		t.Error("a tampered download was installed")
	}
}

func TestNodeWithAnUnknownMajorVersion(t *testing.T) {
	m := New(t.TempDir())
	m.NodeDist = newFakeDist(t).URL
	if _, err := m.Node(context.Background(), "99", io.Discard); err == nil || !strings.Contains(err.Error(), "no Node 99 release") {
		t.Errorf("Node(99) error = %v", err)
	}
}

func TestExtractRefusesEntriesOutsideTheFolder(t *testing.T) {
	for _, name := range []string{"../evil", "a/../../evil", "/etc/evil"} {
		if _, err := within(t.TempDir(), name); err == nil {
			t.Errorf("within(%q) succeeded", name)
		}
	}
	if got, err := within("/dst", "node-v24/bin/node"); err != nil || got != filepath.Join("/dst", "node-v24", "bin", "node") {
		t.Errorf("within(node-v24/bin/node) = %q, %v", got, err)
	}

	archive := filepath.Join(t.TempDir(), "evil.tar.gz")
	writeTarGz(t, archive, map[string]string{"../escaped": "x"})
	if err := extract(archive, "evil.tar.gz", filepath.Join(t.TempDir(), "out")); err == nil {
		t.Error("extracting an escaping archive succeeded")
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"24.10.0", "24.9.3", true}, {"24.9.3", "24.10.0", false}, {"24.1.0", "24.1.0", false}} {
		if got := newer(c.a, c.b); got != c.want {
			t.Errorf("newer(%s, %s) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

// Real downloads, for CI and manual checks: CUBBY_NETWORK_TESTS=1.
func TestRealPythonAndNode(t *testing.T) {
	if os.Getenv("CUBBY_NETWORK_TESTS") == "" {
		t.Skip("set CUBBY_NETWORK_TESTS=1 to download real toolchains")
	}
	ctx := context.Background()
	m := New(t.TempDir())
	var log bytes.Buffer
	t.Cleanup(func() {
		if t.Failed() {
			t.Log(log.String())
		}
	})

	node, err := m.Node(ctx, "24", &log)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(node.BinDir, exe("node"))); err != nil {
		t.Fatal(err)
	}

	venv := filepath.Join(t.TempDir(), ".venv")
	if err := m.CreateVenv(ctx, "3.12", venv, &log); err != nil {
		t.Fatal(err)
	}
	reqs := filepath.Join(t.TempDir(), "requirements.txt")
	if err := os.WriteFile(reqs, []byte("six\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := m.InstallRequirements(ctx, venv, reqs, &log); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(VenvPython(venv)); err != nil {
		t.Fatal(err)
	}
}

// fakeDist serves a tiny Node release index, checksums, and archives.
type fakeDist struct {
	*httptest.Server
	tamper bool
}

func newFakeDist(t *testing.T) *fakeDist {
	t.Helper()
	archives := map[string][]byte{}
	sums := map[string]string{}
	for _, version := range []string{"24.22.2", "24.21.0"} {
		name, err := nodeArchive(version)
		if err != nil {
			t.Skip(err)
		}
		top := strings.TrimSuffix(strings.TrimSuffix(name, ".tar.gz"), ".zip")
		bin := top + "/bin/node"
		if runtime.GOOS == "windows" {
			bin = top + "/node.exe"
		}
		path := filepath.Join(t.TempDir(), name)
		if strings.HasSuffix(name, ".zip") {
			writeZip(t, path, map[string]string{bin: "fake node"})
		} else {
			writeTarGz(t, path, map[string]string{bin: "fake node"})
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		archives["/v"+version+"/"+name] = data
		sums["/v"+version+"/SHASUMS256.txt"] = hex.EncodeToString(sum[:]) + "  " + name + "\n"
	}

	d := &fakeDist{}
	d.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/index.json":
			_, _ = io.WriteString(w, `[{"version":"v27.0.0-alpha.1"},{"version":"v26.1.0"},{"version":"v24.22.2"},{"version":"v24.21.0"}]`)
		case sums[r.URL.Path] != "":
			_, _ = io.WriteString(w, sums[r.URL.Path])
		case archives[r.URL.Path] != nil:
			data := archives[r.URL.Path]
			if d.tamper {
				data = append([]byte{}, data...)
				data[len(data)-1] ^= 0xff
			}
			_, _ = w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(d.Close)
	return d
}

func writeTarGz(t *testing.T, path string, files map[string]string) {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, content := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(tw, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

package toolchain

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/Joh221105/cubby/internal/archive"
	"github.com/Joh221105/cubby/internal/github/httpclient"
)

// Node returns an installed Node for the given major version ("24"),
// downloading the newest release of it if none is cached. Progress goes to
// log.
func (m *Manager) Node(ctx context.Context, major string, log io.Writer) (Toolchain, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	root := filepath.Join(m.dir, "node")
	if version, ok := newestInstalled(root, major); ok {
		return nodeToolchain(root, version), nil
	}
	version, err := m.latestNode(ctx, major)
	if err != nil {
		return Toolchain{}, err
	}
	progress(log, "Downloading Node %s", version)
	if err := m.installNode(ctx, root, version); err != nil {
		return Toolchain{}, fmt.Errorf("installing Node %s: %w", version, err)
	}
	return nodeToolchain(root, version), nil
}

func nodeToolchain(root, version string) Toolchain {
	bin := filepath.Join(root, version)
	if runtime.GOOS != "windows" {
		bin = filepath.Join(bin, "bin") // Windows builds keep node.exe at the top
	}
	return Toolchain{Kind: "node", Version: version, BinDir: bin}
}

// maxNodeIndex bounds the list of releases, about 300 KB today.
const maxNodeIndex = 16 << 20

// latestNode finds the newest stable release with the given major version.
func (m *Manager) latestNode(ctx context.Context, major string) (string, error) {
	body, err := m.get(ctx, m.NodeDist+"/index.json")
	if err != nil {
		return "", err
	}
	defer body.Close() //nolint:errcheck // read-only
	var releases []struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(httpclient.Limit(body, maxNodeIndex)).Decode(&releases); err != nil {
		return "", fmt.Errorf("reading the list of Node releases: %w", err)
	}
	// The list is newest first and includes prereleases like "v27.0.0-alpha".
	for _, r := range releases {
		v := strings.TrimPrefix(r.Version, "v")
		if strings.HasPrefix(v, major+".") && !strings.Contains(v, "-") {
			return v, nil
		}
	}
	return "", fmt.Errorf("there is no Node %s release", major)
}

func (m *Manager) installNode(ctx context.Context, root, version string) error {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	file, err := nodeArchive(version)
	if err != nil {
		return err
	}
	base := fmt.Sprintf("%s/v%s/", m.NodeDist, version)
	sums, err := m.getText(ctx, base+"SHASUMS256.txt")
	if err != nil {
		return err
	}
	sum, err := checksumFor(sums, file)
	if err != nil {
		return err
	}
	archive, err := m.fetch(ctx, base+file, sum, root)
	if err != nil {
		return err
	}
	defer os.Remove(archive) //nolint:errcheck // a leftover download is only wasted space

	return installArchive(archive, file, filepath.Join(root, version))
}

// installArchive unpacks an archive into a staging folder next to dst, then
// moves its contents into place, so a half-unpacked toolchain never looks
// installed.
func installArchive(archiveFile, name, dst string) error {
	staging, err := os.MkdirTemp(filepath.Dir(dst), ".unpack-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging) //nolint:errcheck // leftovers in a hidden folder are harmless
	unpacked := filepath.Join(staging, "files")
	if err := archive.Extract(archiveFile, name, unpacked); err != nil {
		return err
	}
	top, err := archive.OnlyChild(unpacked)
	if err != nil {
		return err
	}
	return os.Rename(top, dst)
}

// nodeArchive is the release file for this platform.
func nodeArchive(version string) (string, error) {
	arch := map[string]string{"amd64": "x64", "arm64": "arm64"}[runtime.GOARCH]
	switch {
	case arch == "":
	case runtime.GOOS == "darwin":
		return fmt.Sprintf("node-v%s-darwin-%s.tar.gz", version, arch), nil
	case runtime.GOOS == "windows":
		return fmt.Sprintf("node-v%s-win-%s.zip", version, arch), nil
	}
	return "", fmt.Errorf("no Node builds for %s/%s", runtime.GOOS, runtime.GOARCH)
}

// newestInstalled finds the newest installed version with the given major.
func newestInstalled(root, major string) (string, bool) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", false // nothing installed yet
	}
	best := ""
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), major+".") && (best == "" || newer(e.Name(), best)) {
			best = e.Name()
		}
	}
	return best, best != ""
}

// newer reports whether version a ("24.10.0") is newer than b ("24.9.3").
func newer(a, b string) bool {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		x, _ := strconv.Atoi(as[i]) // non-numbers sort as 0
		y, _ := strconv.Atoi(bs[i])
		if x != y {
			return x > y
		}
	}
	return len(as) > len(bs)
}

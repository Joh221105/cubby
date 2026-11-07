package layout

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRootHonorsOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(HomeEnv, dir)
	if got, err := Root(); err != nil || got != dir {
		t.Errorf("Root() = %q, %v; want %q", got, err, dir)
	}
}

func TestRootUsesThePlatformDataFolder(t *testing.T) {
	t.Setenv(HomeEnv, "")
	var want string
	switch runtime.GOOS {
	case "darwin":
		want = filepath.Join("Library", "Application Support", "Cubby")
	case "windows":
		local := t.TempDir()
		t.Setenv("LOCALAPPDATA", local)
		want = filepath.Join(local, "Cubby")
	default:
		t.Skip("Cubby supports macOS and Windows only")
	}
	got, err := Root()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(got, want) {
		t.Errorf("Root() = %q, want it to end in %q", got, want)
	}
}

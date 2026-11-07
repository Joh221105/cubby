package layout

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDefaultHonorsOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(HomeEnv, dir)
	if got, err := Default(); err != nil || got.Root != dir {
		t.Errorf("Default() = %q, %v; want %q", got.Root, err, dir)
	}
}

func TestDefaultUsesThePlatformDataFolder(t *testing.T) {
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
	got, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(got.Root, want) {
		t.Errorf("Default() = %q, want it to end in %q", got.Root, want)
	}
}

func TestPaths(t *testing.T) {
	l := Layout{Root: filepath.FromSlash("/cubby")}
	for got, want := range map[string]string{
		l.Database():                             "/cubby/cubby.db",
		l.Version("dev.john.serve", "0.4.0+abc"): "/cubby/apps/dev.john.serve/0.4.0+abc",
		l.Data("dev.john.serve"):                 "/cubby/data/dev.john.serve",
		l.Logs("dev.john.serve"):                 "/cubby/logs/dev.john.serve",
	} {
		if want = filepath.FromSlash(want); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

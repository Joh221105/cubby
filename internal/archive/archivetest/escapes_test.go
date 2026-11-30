package archivetest

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestEscapes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need extra privileges on Windows")
	}
	type links map[string]string
	for name, tt := range map[string]struct {
		links links
		want  bool
	}{
		"no links":                  {links{}, false},
		"inside":                    {links{"a/l": "../b"}, false},
		"dangling inside":           {links{"l": "missing/x"}, false},
		"the root":                  {links{"a/l": ".."}, false},
		"a loop":                    {links{"l": "m", "m": "l"}, false},
		"outside":                   {links{"l": ".."}, true},
		"dangling outside":          {links{"l": "../missing"}, true},
		"dangling absolute":         {links{"l": "/missing"}, true},
		"dangling through a link":   {links{"a/b/up": "../..", "l": "a/b/up/../missing"}, true},
		"out and back in":           {links{"l": "../app/a"}, true},
		"a missing name, then out":  {links{"l": "missing/../../x"}, true},
		"through a dangling escape": {links{"a/l": "../../missing", "m": "a/l/x"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			parent := t.TempDir()
			for _, dir := range []string{"a/b", "b"} {
				if err := os.MkdirAll(filepath.Join(parent, "app", dir), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			for at, target := range tt.links {
				if err := os.Symlink(target, filepath.Join(parent, "app", at)); err != nil {
					t.Fatal(err)
				}
			}
			got, err := Escapes(parent, "app")
			if err != nil || (len(got) > 0) != tt.want {
				t.Errorf("Escapes() = %q, %v; want any: %v", got, err, tt.want)
			}
		})
	}

	parent := t.TempDir()
	if err := os.WriteFile(filepath.Join(parent, "evil"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := Escapes(parent, "app"); err != nil || len(got) != 1 {
		t.Errorf("Escapes() with a stray file = %q, %v", got, err)
	}
}

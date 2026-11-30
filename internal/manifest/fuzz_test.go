package manifest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// FuzzParse checks that no document panics the validator, and that every
// diagnostic it reports points somewhere an editor can jump to.
func FuzzParse(f *testing.F) {
	for _, data := range fixtureData(f) {
		f.Add(data)
	}
	f.Add(commandManifest("pip install $CUBBY_DATA_DIR", `python "${CUBBY_PROT}`))
	files := fstest.MapFS{"assets/icon.png": file(), "site/index.html": file()}
	f.Fuzz(func(t *testing.T, data []byte) {
		m, diags := Parse(data, Options{Files: files})
		if (m == nil) != diags.HasErrors() {
			t.Errorf("manifest returned: %v, errors: %v; want exactly one", m != nil, diags.HasErrors())
		}
		lines := strings.Split(string(data), "\n")
		for _, d := range diags {
			if d.File != FileName || d.Message == "" || d.Fix == "" || (d.Severity != SeverityError && d.Severity != SeverityWarning) {
				t.Errorf("incomplete diagnostic %+v", d)
			}
			switch {
			case d.Line == 0 && d.Column == 0: // the whole file
			case d.Line < 1 || d.Line > len(lines):
				t.Errorf("line %d isn't in the file's %d lines:\n%s", d.Line, len(lines), d)
			case d.Column < 1 || d.Column > len(lines[d.Line-1])+1: // just past the end is fine
				t.Errorf("column %d isn't in line %d, which is %d long:\n%s", d.Column, d.Line, len(lines[d.Line-1]), d)
			}
		}
	})
}

// FuzzExpand checks variable references: expanding never panics and fills in
// only Cubby's variables, and checking the same text as a command reports
// valid positions.
func FuzzExpand(f *testing.F) {
	for _, s := range []string{
		"", "$", "${", "$CUBBY_", "--port $CUBBY_PORT", "--port=${CUBBY_PORT}", "$CUBBY_DATA_DIR/course.db",
		`python -c "open('$CUBBY_DATA_DIR/x')"`, `\`, `"\`, "$HOME ${CUBBY_APP_ID $CUBBY_PROT", "$CUBBY_PORT$CUBBY_PORT",
	} {
		f.Add(s)
	}
	values := map[string]string{"CUBBY_APP_ID": "dev.john.notes", "CUBBY_PORT": "5173", "CUBBY_DATA_DIR": "/Application Support/data"}
	f.Fuzz(func(t *testing.T, s string) {
		got := Expand(s, values)
		if got != s && !strings.Contains(s, "$CUBBY_") && !strings.Contains(s, "${CUBBY_") {
			t.Errorf("Expand(%q) = %q, want it unchanged", s, got)
		}
		if same := Expand(s, nil); same != s {
			t.Errorf("Expand(%q) without values = %q, want it unchanged", s, same)
		}

		v := &validator{file: FileName, pos: positionIndex{"setup.run": {line: 3, column: 1}}}
		v.checkCommand("setup.run", s)
		for _, d := range v.diags {
			if d.Line != 3 || d.Column != 1 || d.Message == "" || d.Fix == "" {
				t.Errorf("checking %q: diagnostic %+v, want it at 3:1", s, d)
			}
		}
	})
}

// BenchmarkParse validates every fixture, valid and not.
func BenchmarkParse(b *testing.B) {
	for name, data := range fixtureData(b) {
		b.Run(name, func(b *testing.B) {
			b.SetBytes(int64(len(data)))
			b.ReportAllocs()
			for b.Loop() {
				Parse(data, Options{})
			}
		})
	}
}

// fixtureData is every fixture's contents, by path below testdata.
func fixtureData(tb testing.TB) map[string][]byte {
	tb.Helper()
	paths, err := filepath.Glob("testdata/*valid/*.toml")
	if err != nil || len(paths) == 0 {
		tb.Fatalf("no fixtures found (err: %v)", err)
	}
	fixtures := make(map[string][]byte, len(paths))
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			tb.Fatal(err)
		}
		fixtures[filepath.ToSlash(strings.TrimPrefix(path, "testdata"+string(filepath.Separator)))] = data
	}
	return fixtures
}

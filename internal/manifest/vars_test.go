package manifest

import (
	"fmt"
	"strings"
	"testing"
)

// commandManifest is a valid manifest with setup and launch commands.
func commandManifest(setup, run string) []byte {
	return fmt.Appendf(nil, `schema = 1
[app]
id = "dev.john.notes"
name = "Notes"
version = "1.0.0"
[runtime]
kind = "python"
version = "3.12"
[setup]
run = '''%s'''
[launch]
type = "window"
run = '''%s'''
env = { DB = "$CUBBY_DATA_DIR/notes.db" }
`, setup, run)
}

// $CUBBY_DATA_DIR holds a space on macOS, so unquoted in a command it becomes
// two words. That's a warning: the manifest still installs and runs as before.
func TestUnquotedDataDirInACommandIsAWarning(t *testing.T) {
	for _, tt := range []struct {
		command string
		warn    bool
	}{
		{`python notes.py --db $CUBBY_DATA_DIR/notes.db`, true},
		{`python notes.py --db=${CUBBY_DATA_DIR}/notes.db`, true},
		{`cd "a b" && python notes.py $CUBBY_DATA_DIR`, true},
		{`echo \"$CUBBY_DATA_DIR\"`, true},
		{`echo "\\"$CUBBY_DATA_DIR`, true},
		{`python notes.py --db "$CUBBY_DATA_DIR/notes.db"`, false},
		{`python notes.py "--db=${CUBBY_DATA_DIR}/notes.db"`, false},
		{`python notes.py --db '$CUBBY_DATA_DIR/notes.db'`, false},
		{`python -c "open('$CUBBY_DATA_DIR/notes.db')"`, false},
		{`python -c "print(\"$CUBBY_DATA_DIR\")"`, false},
		{`streamlit run app.py --server.port $CUBBY_PORT --title $CUBBY_APP_ID`, false},
	} {
		for key, data := range map[string][]byte{
			"setup.run":  commandManifest(tt.command, "python notes.py"),
			"launch.run": commandManifest("pip check", tt.command),
		} {
			m, diags := Parse(data, Options{})
			if m == nil {
				t.Errorf("%s = %q: not valid: %v", key, tt.command, diags)
			}
			warned := len(diags) == 1 && diags[0].Severity == SeverityWarning &&
				strings.Contains(diags[0].Message, "`"+key+"` uses $CUBBY_DATA_DIR without quotes") && diags[0].Fix != ""
			if warned != tt.warn || len(diags) > 1 {
				t.Errorf("%s = %q: diagnostics %v, want a warning: %v", key, tt.command, diags, tt.warn)
			}
		}
	}
}

// Native apps start a file rather than run a shell command, and env values
// never pass through a shell.
func TestDataDirOutsideCommandsNeedsNoQuotes(t *testing.T) {
	data := `schema = 1
[app]
id = "dev.john.game"
name = "Game"
version = "1.0.0"
[runtime]
kind = "native"
[launch]
type = "window"
run = "$CUBBY_DATA_DIR"
env = { SAVES = "$CUBBY_DATA_DIR/saves" }
`
	if _, diags := Parse([]byte(data), Options{}); len(diags) != 0 {
		t.Errorf("diagnostics = %v, want none", diags)
	}
}

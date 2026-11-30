package manifest

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Variables are set by Cubby for every setup and launch. Commands and env
// values can refer to them as $NAME or ${NAME} on every platform; Cubby fills
// them in itself rather than leaving it to the shell (see DECISIONS.md D-015).
var Variables = []string{"CUBBY_APP_ID", "CUBBY_DATA_DIR", "CUBBY_PORT"}

var varRef = regexp.MustCompile(`\$\{?(CUBBY_[A-Za-z0-9_]*)\}?`)

// Expand replaces references to Cubby's variables in s with their values.
// References to names not in values are left as they are.
func Expand(s string, values map[string]string) string {
	return varRef.ReplaceAllStringFunc(s, func(ref string) string {
		if value, ok := values[varRef.FindStringSubmatch(ref)[1]]; ok {
			return value
		}
		return ref
	})
}

// checkVars reports references to CUBBY_ variables Cubby doesn't set, which
// are almost always typos.
func (v *validator) checkVars(key, s string) {
	for _, ref := range varRef.FindAllStringSubmatch(s, -1) {
		name := ref[1]
		if slices.Contains(Variables, name) {
			continue
		}
		fix := "use $" + strings.Join(Variables, ", $")
		if guess, ok := closest(name, lower(Variables)); ok {
			fix = fmt.Sprintf("did you mean $%s?", strings.ToUpper(guess))
		}
		v.fail(key, fmt.Sprintf("`%s` uses $%s, which Cubby doesn't set", key, name), fix)
	}
}

// checkCommand checks a command that Cubby runs through the shell.
func (v *validator) checkCommand(key, command string) {
	v.checkVars(key, command)
	if hasUnquoted(command, "CUBBY_DATA_DIR") {
		v.warn(key, fmt.Sprintf("`%s` uses $CUBBY_DATA_DIR without quotes, but its path can contain spaces "+
			`(on macOS it's in "Application Support"), which split it into separate words`, key),
			`put it in double quotes, which work on macOS and Windows, e.g. run = 'app --data "$CUBBY_DATA_DIR/app.db"'`)
	}
}

// hasUnquoted reports whether command refers to a variable outside quotes.
// Cubby fills variables in as plain text, so the shell splits such a value at
// its spaces.
func hasUnquoted(command, name string) bool {
	for _, ref := range varRef.FindAllStringSubmatchIndex(command, -1) {
		if command[ref[2]:ref[3]] == name && !endsInQuotes(command[:ref[0]]) {
			return true
		}
	}
	return false
}

// endsInQuotes reports whether s leaves a quote open. It reads quotes the way
// sh does, without looking inside things like $(...), which is close enough
// for a warning.
func endsInQuotes(s string) bool {
	var quote byte // the open quote, or 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' && quote != '\'':
			i++ // the next character is literal
		case quote == 0 && (c == '"' || c == '\''):
			quote = c
		case c == quote:
			quote = 0
		}
	}
	return quote != 0
}

func lower(items []string) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = strings.ToLower(item)
	}
	return out
}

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

func lower(items []string) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = strings.ToLower(item)
	}
	return out
}

package proc

import (
	"os"
	"slices"
	"strings"
)

// Environ is the part of Cubby's own environment that the programs it runs
// may see: everything except Cubby's GitHub settings, which can hold a token
// that reads the user's private repositories.
func Environ() []string {
	return slices.DeleteFunc(os.Environ(), func(entry string) bool {
		return strings.HasPrefix(strings.ToUpper(entry), "CUBBY_GITHUB_") // names ignore case on Windows
	})
}

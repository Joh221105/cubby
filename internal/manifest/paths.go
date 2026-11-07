package manifest

import (
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"
)

var windowsDrive = regexp.MustCompile(`^[A-Za-z]:`)

// checkRelPath reports p unless it is a forward-slash path inside the app
// folder. Manifests are shared between macOS and Windows, so backslashes and
// absolute paths are always mistakes.
func (v *validator) checkRelPath(key, p string) bool {
	switch {
	case strings.TrimSpace(p) == "":
		v.fail(key, fmt.Sprintf("`%s` must not be empty", key), "set it to a path inside the app folder")
	case strings.Contains(p, `\`):
		v.fail(key, fmt.Sprintf("`%s` must use forward slashes", key),
			fmt.Sprintf("use %q", strings.ReplaceAll(p, `\`, "/")))
	case strings.HasPrefix(p, "/") || windowsDrive.MatchString(p):
		v.fail(key, fmt.Sprintf("`%s` must be relative to the app folder, got %q", key, p),
			"remove the leading / or drive letter")
	case !fs.ValidPath(path.Clean(p)):
		v.fail(key, fmt.Sprintf("`%s` must stay inside the app folder, got %q", key, p),
			"remove `..` from the path")
	default:
		return true
	}
	return false
}

type entryKind int

const (
	anyEntry entryKind = iota
	fileEntry
	dirEntry
)

// checkExists reports p if it is missing from the app folder or is the wrong
// kind of entry. It does nothing when the validator has no folder to check,
// such as when validating a manifest on its own.
func (v *validator) checkExists(key, p string, want entryKind) {
	if v.files == nil {
		return
	}
	info, err := fs.Stat(v.files, path.Clean(p))
	switch {
	case err != nil:
		v.fail(key, fmt.Sprintf("`%s` points to %q, which doesn't exist", key, p),
			"add it, or fix the path (it's relative to the folder holding cubby.toml)")
	case want == fileEntry && info.IsDir():
		v.fail(key, fmt.Sprintf("`%s` points to %q, which is a folder, not a file", key, p), "point it at a file")
	case want == dirEntry && !info.IsDir():
		v.fail(key, fmt.Sprintf("`%s` points to %q, which is a file, not a folder", key, p), "point it at a folder")
	}
}

// checkFile checks that p is a valid relative path to a file in the app folder.
func (v *validator) checkFile(key, p string) {
	if v.checkRelPath(key, p) {
		v.checkExists(key, p, fileEntry)
	}
}

package manifest

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Options configures Parse.
type Options struct {
	// FileName is shown in diagnostics. It defaults to "cubby.toml".
	FileName string
	// Files is the app folder. When set, paths the manifest references, such
	// as the icon and screenshots, must exist in it.
	Files fs.FS
}

// Parse validates a manifest. It returns every problem it finds, and returns a
// Manifest only when none of them are errors.
func Parse(data []byte, opts Options) (*Manifest, Diagnostics) {
	v := &validator{file: cmp.Or(opts.FileName, FileName), files: opts.Files}

	var doc map[string]any
	if err := toml.Unmarshal(data, &doc); err != nil {
		v.syntaxError(err)
		return nil, v.diags
	}
	v.pos = indexPositions(data)
	m := v.manifest(&table{v: v, values: doc})

	diags := v.diags.normalize()
	if diags.HasErrors() {
		return nil, diags
	}
	return m, diags
}

// Load reads and validates a manifest. path is an app folder, in which case
// its cubby.toml is read, or a manifest file. Paths the manifest references
// are checked against the folder holding it. The error is non-nil only when
// the manifest can't be read.
func Load(path string) (*Manifest, Diagnostics, error) {
	file := path
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		file = filepath.Join(path, FileName)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, nil, err
	}
	m, diags := Parse(data, Options{FileName: file, Files: os.DirFS(filepath.Dir(file))})
	return m, diags, nil
}

// validator collects diagnostics while a manifest is decoded.
type validator struct {
	file  string
	pos   positionIndex
	files fs.FS
	diags Diagnostics
}

// fail records an error at the line where key appears.
func (v *validator) fail(key, message, fix string) {
	v.report(SeverityError, key, message, fix)
}

// warn records a warning at the line where key appears.
func (v *validator) warn(key, message, fix string) {
	v.report(SeverityWarning, key, message, fix)
}

func (v *validator) report(severity Severity, key, message, fix string) {
	pos := v.pos.lookup(key)
	v.diags = append(v.diags, Diagnostic{
		File:     v.file,
		Line:     pos.line,
		Column:   pos.column,
		Severity: severity,
		Message:  message,
		Fix:      fix,
	})
}

// syntaxError records a TOML syntax error. Nothing else is checked after one,
// since the rest of the document can't be trusted.
func (v *validator) syntaxError(err error) {
	d := Diagnostic{
		File:     v.file,
		Severity: SeverityError,
		Message:  "invalid TOML: " + strings.TrimPrefix(err.Error(), "toml: "),
		Fix:      "fix the syntax on this line; the format is described at https://toml.io",
	}
	var decodeErr *toml.DecodeError
	if errors.As(err, &decodeErr) {
		d.Line, d.Column = decodeErr.Position()
	}
	v.diags = append(v.diags, d)
}

// enum checks that value is one of allowed, suggesting the closest one when it
// looks like a typo. It returns "" for an invalid value.
func enum[T ~string](v *validator, key, value string, allowed ...T) T {
	names := make([]string, len(allowed))
	for i, a := range allowed {
		if string(a) == value {
			return a
		}
		names[i] = string(a)
	}
	list := quoteList(names)
	fix := "use one of " + list
	if guess, ok := closest(value, names); ok {
		fix = fmt.Sprintf("did you mean %q?", guess)
	}
	v.fail(key, fmt.Sprintf("`%s` must be one of %s, got %q", key, list, value), fix)
	return ""
}

// quoteList formats items as `"a", "b", "c"`.
func quoteList(items []string) string {
	quoted := make([]string, len(items))
	for i, item := range items {
		quoted[i] = fmt.Sprintf("%q", item)
	}
	return strings.Join(quoted, ", ")
}

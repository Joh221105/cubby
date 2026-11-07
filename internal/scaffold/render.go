package scaffold

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"text/template"
)

// Render writes d as a commented cubby.toml. The comments explain each
// setting, so the file doubles as documentation of the format.
func Render(d Draft) []byte {
	var buf bytes.Buffer
	if err := manifestTemplate.Execute(&buf, d); err != nil {
		panic(err) // the template is fixed and covered by tests
	}
	// Collapse the blank lines left by optional sections.
	out := strings.ReplaceAll(buf.String(), "\n\n\n", "\n\n")
	return []byte(strings.TrimLeft(out, "\n"))
}

var manifestTemplate = template.Must(template.New("cubby.toml").Funcs(template.FuncMap{
	// TOML basic strings share Go's escapes for what we write.
	"q": func(v any) string { return strconv.Quote(fmt.Sprint(v)) },
	"list": func(items []string) string {
		quoted := make([]string, len(items))
		for i, item := range items {
			quoted[i] = strconv.Quote(item)
		}
		return "[" + strings.Join(quoted, ", ") + "]"
	},
	"env": func(vars []EnvVar) string {
		pairs := make([]string, len(vars))
		for i, v := range vars {
			pairs[i] = v.Name + " = " + strconv.Quote(v.Value)
		}
		return "{ " + strings.Join(pairs, ", ") + " }"
	},
}).Parse(`
# cubby.toml tells Cubby how to install and launch this app.
# Check it with ` + "`cubby validate`" + `, then add the app with ` + "`cubby import`" + `.
schema = 1

[app]
id = {{q .ID}}  # reverse-DNS and permanent: don't change it once shared
name = {{q .Name}}
version = {{q .Version}}  # semver; bump it when you share a new release
summary = {{q .Summary}}
# icon = "assets/icon.png"
# screenshots = ["assets/screenshot.png"]
# tags = ["tools"]         # tags become collections in the library
# network = "none"         # none | optional | required, shown before install

[runtime]
kind = {{q .Kind}}  # native | static | python | node
{{- if .RuntimeVersion}}
version = {{q .RuntimeVersion}}
{{- end}}
{{- if .NodeTool}}
tools = { node = {{q .NodeTool}} }  # extra toolchains, available during setup and launch
{{- end}}

{{if or .Requirements .SetupRun -}}
# Runs once per installed version, in the background.
[setup]
{{- if .Requirements}}
requirements = {{q .Requirements}}
{{- end}}
{{- if .SetupRun}}
run = {{q .SetupRun}}
{{- end}}
{{- end}}
{{if not (or .MacOSRun .WindowsRun)}}
[launch]
type = {{q .LaunchType}}  # window | web-server | static-site | cli
{{- if .Root}}
root = {{q .Root}}  # the folder Cubby serves
{{- end}}
{{- if .Run}}
run = {{q .Run}}
{{- end}}
{{- if .Env}}
# Cubby's values under the app's own names. $CUBBY_PORT is a free port and
# $CUBBY_DATA_DIR is a folder for the app's data that survives updates.
env = {{env .Env}}
{{- end}}
{{- if eq (printf "%s" .LaunchType) "web-server" "static-site"}}
# open = "browser"  # web apps open in a window of their own; "browser" uses the default browser
{{- end}}
{{- end}}
{{- if .MacOSRun}}

# A different executable on each platform.
[launch.macos]
type = "window"
run = {{q .MacOSRun}}
{{- end}}
{{- if .WindowsRun}}

[launch.windows]
type = "window"
run = {{q .WindowsRun}}
{{- end}}

{{if .Exclude -}}
[package]
exclude = {{list .Exclude}}  # never copied into the library
{{- end}}
`))

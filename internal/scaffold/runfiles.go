package scaffold

import (
	"cmp"
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"
)

// Run files say how a project is started. Their text is never copied into a
// draft: a command is only used to learn which file, module, or package it
// starts, that is checked against the project, and Cubby's own command for it
// is drafted.

// startHint is what a command in a run file starts.
type startHint struct {
	launcher string // streamlit, gradio, asgi, wsgi, django, python, node, npm
	file     string // the source file, in the project; empty for npm
	dir      string // where it starts from
	module   string // asgi and wsgi: the module, as written
	attr     string // asgi and wsgi: what the module calls its app
	factory  bool
	script   string // npm: the script's name
}

const (
	maxRunLines   = 3000
	maxRunLineLen = 400
	maxRunFiles   = 12
)

var (
	dockerName   = regexp.MustCompile(`(?i)^(dockerfile([.-][\w.-]+)?|[\w-]+\.dockerfile)$`)
	fenceLine    = regexp.MustCompile("^\\s*(```+|~~~+)\\s*([\\w+-]*)")
	promptStart  = regexp.MustCompile(`^\s*(?:\([\w.-]+\)\s*)?(?:[$%>❯]|PS [^>]*>|C:\\[^>]*>)\s+`)
	inlineCode   = regexp.MustCompile("`([^`\n]{4,200})`")
	assignment   = regexp.MustCompile(`^[A-Za-z_]\w*=`)
	pythonName   = regexp.MustCompile(`^(python(\d(\.\d+)?)?|py)$`)
	frontEntry   = regexp.MustCompile(`(?m)^app_file:[ \t]*["']?([^"'\n#]+?)["']?[ \t\r]*$`)
	frontSDK     = regexp.MustCompile(`(?m)^sdk:[ \t]*["']?(gradio|streamlit)\b`)
	shellLangs   = map[string]bool{"": true, "bash": true, "sh": true, "shell": true, "console": true, "zsh": true, "cmd": true, "powershell": true, "bat": true, "text": true, "shellsession": true, "terminal": true, "batch": true, "txt": true}
	utilityFile  = regexp.MustCompile(`(?i)(^|[/_-])(init|seed|train|tests?|build|generate|create|migrate|setup|download|convert|scrape|eval|evaluate|benchmarks?|preprocess|prepare|import|export|check|validate|install|update|predict|inference)([_./-]|$)`)
	startScripts = map[string]bool{"start": true, "dev": true, "serve": true, "preview": true}
)

// runFileHint is what the project's run files say to start, from the most
// direct source that names something in the project.
func (p *project) runFileHint() (startHint, string, bool) {
	if p.rules.has(RuleDockerfile) {
		if h, from, ok := p.dockerHint(); ok {
			return h, from, true
		}
	}
	if p.rules.has(RuleProcfile) {
		for _, name := range p.top {
			if !strings.EqualFold(name, "Procfile") || !p.set[name] {
				continue
			}
			if line := procfileWeb(string(p.read(name))); line != "" {
				if h, ok := p.lastHint(line, "."); ok {
					return h, name, true
				}
			}
		}
	}
	if p.rules.has(RuleREADME) {
		if name := p.readmeName(); name != "" {
			if h, ok := p.readmeHint(string(p.read(name))); ok {
				return h, name, true
			}
		}
	}
	return startHint{}, "", false
}

// --- Dockerfile ---

// dockerStart is the parts of a Dockerfile's last stage that say what starts.
type dockerStart struct {
	lines  []string // to try, best first
	copies []string // folders copied in, where a command may start
	flask  string   // FLASK_APP
}

func (p *project) dockerHint() (startHint, string, bool) {
	var files []string
	for _, f := range p.files {
		if strings.Count(f, "/") <= 2 && dockerName.MatchString(path.Base(f)) && p.inScope(f) {
			files = append(files, f)
		}
	}
	slices.SortStableFunc(files, func(a, b string) int {
		plain := func(f string) int { return bool2int(!strings.EqualFold(path.Base(f), "Dockerfile")) }
		return cmp.Or(cmp.Compare(strings.Count(a, "/"), strings.Count(b, "/")), cmp.Compare(plain(a), plain(b)), strings.Compare(a, b))
	})
	for _, f := range files[:min(len(files), maxRunFiles)] {
		start := parseDockerfile(string(p.read(f)))
		folder := path.Dir(f)
		dirs := []string{folder, "."}
		for _, c := range start.copies {
			for _, dir := range []string{path.Join(folder, c), path.Clean(c)} {
				if p.dirs[dir] && !slices.Contains(dirs, dir) {
					dirs = append(dirs, dir)
				}
			}
		}
		for _, line := range start.lines {
			if start.flask != "" {
				line = "FLASK_APP=" + start.flask + " " + line
			}
			for _, dir := range dirs {
				if h, ok := p.lastHint(line, dir); ok {
					return h, f, true
				}
			}
		}
	}
	return startHint{}, "", false
}

// parseDockerfile reads the last stage's CMD and ENTRYPOINT.
func parseDockerfile(text string) dockerStart {
	var out dockerStart
	var cmdLine, entry string
	for _, line := range dockerLines(text) {
		op, rest, _ := strings.Cut(line, " ")
		rest = strings.TrimSpace(rest)
		switch strings.ToUpper(op) {
		case "FROM":
			cmdLine, entry, out = "", "", dockerStart{}
		case "CMD":
			cmdLine = execForm(rest)
		case "ENTRYPOINT":
			entry = execForm(rest)
		case "ENV":
			if v, ok := strings.CutPrefix(rest, "FLASK_APP"); ok {
				if v = strings.Trim(v, " =\"'"); safePath(v) {
					out.flask = v
				}
			}
		case "COPY", "ADD":
			words := strings.Fields(rest)
			if strings.Contains(rest, "--from") || len(words) < 2 || len(out.copies) >= 20 {
				continue
			}
			for _, w := range words[:len(words)-1] {
				if !strings.HasPrefix(w, "-") {
					out.copies = append(out.copies, strings.Trim(w, "/"))
				}
			}
		}
	}
	if entry != "" && cmdLine != "" {
		out.lines = append(out.lines, entry+" "+cmdLine)
	}
	for _, line := range []string{cmdLine, entry} {
		if line != "" {
			out.lines = append(out.lines, line)
		}
	}
	return out
}

// dockerLines joins continued lines and drops comments.
func dockerLines(text string) []string {
	var out []string
	cur := ""
	for line := range limitedLines(text) {
		s := strings.TrimSpace(line)
		if strings.HasPrefix(s, "#") || (s == "" && cur == "") {
			continue
		}
		if next, ok := strings.CutSuffix(s, `\`); ok && len(cur) < 4*maxRunLineLen {
			cur += next + " "
			continue
		}
		out = append(out, cur+s)
		cur = ""
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

// execForm is a CMD's value as one shell line.
func execForm(value string) string {
	var parts []string
	if !strings.HasPrefix(value, "[") || json.Unmarshal([]byte(value), &parts) != nil {
		return value
	}
	if len(parts) == 3 && (path.Base(parts[0]) == "sh" || path.Base(parts[0]) == "bash") && strings.HasPrefix(parts[1], "-") {
		return parts[2]
	}
	for i, part := range parts {
		if strings.ContainsAny(part, " \t;&|#") {
			parts[i] = "'" + strings.ReplaceAll(part, "'", "") + "'"
		}
	}
	return strings.Join(parts, " ")
}

// procfileWeb is the command of a Procfile's web process.
func procfileWeb(text string) string {
	for line := range limitedLines(text) {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "web:"); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}

// limitedLines yields at most maxRunLines lines, skipping overlong ones.
func limitedLines(text string) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		n := 0
		for line := range strings.Lines(text) {
			if n++; n > maxRunLines {
				return
			}
			if line = strings.TrimRight(line, "\r\n"); len(line) <= maxRunLineLen && !yield(line) {
				return
			}
		}
	}
}

// --- README ---

// shellLine is one command-looking line of a README.
type shellLine struct {
	text   string
	inline bool // in running text, not a code block
}

// readmeLines finds a README's shell commands, in order.
func readmeLines(text string) []shellLine {
	var out []shellLine
	fence, lang := "", ""
	for line := range limitedLines(text) {
		if m := fenceLine.FindStringSubmatch(line); m != nil {
			switch {
			case fence == "":
				fence, lang = m[1][:3], strings.ToLower(m[2])
			case strings.HasPrefix(m[1], fence) && m[2] == "":
				fence = ""
			}
			continue
		}
		switch {
		case fence != "":
			if shellLangs[lang] {
				out = append(out, shellLine{strings.TrimSpace(promptStart.ReplaceAllString(line, "")), false})
			}
		case strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t"):
			out = append(out, shellLine{strings.TrimSpace(promptStart.ReplaceAllString(line, "")), false})
		default:
			for _, m := range inlineCode.FindAllStringSubmatch(line, -1) {
				if strings.Contains(m[1], " ") {
					out = append(out, shellLine{strings.TrimSpace(promptStart.ReplaceAllString(m[1], "")), true})
				}
			}
		}
	}
	return out
}

func (p *project) readmeHint(text string) (startHint, bool) {
	if h, ok := p.frontMatterHint(text); ok {
		return h, true
	}
	cwd := "."
	var visited []string
	var best startHint
	found := false
	for _, line := range readmeLines(text) {
		dirs := []string{cwd}
		if !line.inline {
			// A cd lasts past its line, as it would in the reader's terminal.
			if moved, ok := p.follow(line.text, cwd); ok {
				cwd = moved
				visited = append(visited, cwd)
			}
		}
		dirs = append(dirs, ".")
		for i := len(visited) - 1; i >= 0 && len(dirs) < 8; i-- {
			dirs = append(dirs, visited[i])
		}
		for i, dir := range dirs {
			if slices.Contains(dirs[:i], dir) {
				continue
			}
			h, ok := p.lastHint(line.text, dir)
			if !ok || (h.launcher == "python" && utilityFile.MatchString(h.file)) {
				continue
			}
			// A server started directly beats a script that may be anything.
			if h.launcher != "python" {
				return h, true
			}
			if !found {
				best, found = h, true
			}
			break
		}
	}
	return best, found
}

// frontMatterHint reads a Hugging Face Space's settings.
func (p *project) frontMatterHint(text string) (startHint, bool) {
	body, ok := strings.CutPrefix(strings.TrimPrefix(text, "\ufeff"), "---\n")
	if !ok {
		return startHint{}, false
	}
	front, _, ok := strings.Cut(body, "\n---")
	if !ok {
		return startHint{}, false
	}
	sdk := frontSDK.FindStringSubmatch(front)
	if sdk == nil {
		return startHint{}, false
	}
	file := "app.py"
	if m := frontEntry.FindStringSubmatch(front); m != nil {
		file = m[1]
	}
	if file = path.Clean(file); !p.set[file] || !strings.HasSuffix(file, ".py") {
		return startHint{}, false
	}
	return startHint{launcher: sdk[1], file: file, dir: "."}, true
}

// follow is where a line's cd commands lead, if it has any.
func (p *project) follow(line, cwd string) (string, bool) {
	moved := false
	for _, seg := range segments(line) {
		if words := shellWords(seg); len(words) == 2 && words[0] == "cd" {
			moved = true
			switch {
			case p.dirs[path.Join(cwd, words[1])]:
				cwd = path.Join(cwd, words[1])
			case p.dirs[path.Clean(words[1])]:
				cwd = path.Clean(words[1])
			default:
				cwd = "." // the project's own folder, or somewhere unknown
			}
		}
	}
	return cwd, moved
}

// --- Commands ---

// lastHint is what the last recognized command on a line starts. A last
// command whose target isn't in the project means there's no answer: the ones
// before it were only steps.
func (p *project) lastHint(line, cwd string) (startHint, bool) {
	var out startHint
	found := false
	for _, seg := range segments(line) {
		words := shellWords(seg)
		if len(words) == 2 && words[0] == "cd" {
			if dir := path.Join(cwd, words[1]); p.dirs[dir] {
				cwd = dir
			}
			continue
		}
		h, ok, isLaunch := p.commandHint(words, cwd)
		if isLaunch {
			out, found = h, ok
		}
	}
	return out, found
}

// segments splits a line at shell operators outside quotes.
func segments(line string) []string {
	if len(line) > 4*maxRunLineLen {
		return nil
	}
	var out []string
	var quote byte
	start := 0
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == ';' || c == '&' || c == '|':
			out = append(out, line[start:i])
			start = i + 1
		}
	}
	return append(out, line[start:])
}

// shellWords splits a command into words, removing quotes and comments.
func shellWords(seg string) []string {
	var out []string
	var cur strings.Builder
	var quote byte
	inWord := false
	flush := func() {
		if inWord {
			out = append(out, cur.String())
			cur.Reset()
			inWord = false
		}
	}
	for i := 0; i < len(seg); i++ {
		switch c := seg[i]; {
		case quote != 0 && c == quote:
			quote = 0
		case quote != 0:
			cur.WriteByte(c)
		case c == '"' || c == '\'':
			quote, inWord = c, true
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			flush()
		case c == '#' && !inWord:
			return out
		case c == '\\':
			cur.WriteByte('/') // a Windows path, as far as a file name goes
			inWord = true
		default:
			cur.WriteByte(c)
			inWord = true
		}
	}
	flush()
	return out
}

var (
	commandWrappers = map[string]bool{"sudo": true, "exec": true, "nohup": true, "npx": true, "time": true, "dumb-init": true, "tini": true, "cross-env": true, "env": true, "--": true, "-y": true}
	commandRunners  = map[string]bool{"poetry": true, "pipenv": true, "uv": true, "rye": true, "hatch": true, "pdm": true}
	flagsWithValue  = map[string]bool{"-p": true, "--port": true, "-b": true, "--bind": true, "-w": true, "--workers": true, "-k": true, "--worker-class": true,
		"--host": true, "-h": true, "-t": true, "--timeout": true, "-c": true, "--config": true, "--chdir": true, "--app-dir": true, "--log-level": true,
		"--threads": true, "--env-file": true, "--reload-dir": true, "--server.port": true, "--server.address": true, "--name": true, "-e": true,
		"--access-logfile": true, "--error-logfile": true, "--with": true, "--python": true, "--exec": true, "--watch": true, "-r": true, "--require": true,
		"--import": true, "--loader": true, "--app": true, "-A": true, "--project": true, "--directory": true, "--settings": true, "--worker-tmp-dir": true}
)

// commandHint reads one command. isLaunch means it starts something, whether
// or not that is in the project.
func (p *project) commandHint(words []string, cwd string) (h startHint, ok, isLaunch bool) {
	flaskApp := ""
	for len(words) > 0 {
		switch w := words[0]; {
		case assignment.MatchString(w):
			if v, found := strings.CutPrefix(w, "FLASK_APP="); found {
				flaskApp = v
			}
			words = words[1:]
			continue
		case commandWrappers[w]:
			words = words[1:]
			continue
		case commandRunners[w] && len(words) > 2 && words[1] == "run":
			words = words[2:]
			for len(words) > 0 && strings.HasPrefix(words[0], "-") {
				words = words[min(1+bool2int(flagsWithValue[words[0]]), len(words)):]
			}
			if len(words) > 0 && strings.HasSuffix(words[0], ".py") {
				words = append([]string{"python"}, words...)
			}
			continue
		}
		break
	}
	if len(words) == 0 {
		return startHint{}, false, false
	}
	exe, args := strings.TrimSuffix(path.Base(words[0]), ".exe"), words[1:]
	if pythonName.MatchString(exe) {
		return p.pythonHint(args, cwd, flaskApp)
	}
	return p.toolHint(exe, args, cwd, flaskApp)
}

func (p *project) pythonHint(args []string, cwd, flaskApp string) (startHint, bool, bool) {
	for i, a := range args {
		switch {
		case a == "-m" && i+1 < len(args):
			mod, rest := args[i+1], args[i+2:]
			if mod == "waitress" {
				mod = "waitress-serve"
			}
			if h, ok, isLaunch := p.toolHint(mod, rest, cwd, flaskApp); isLaunch {
				return h, ok, true
			}
			if !moduleName.MatchString(mod) {
				return startHint{}, false, false
			}
			if f, ok := p.moduleFile(mod, cwd, "__main__.py"); ok {
				return startHint{launcher: "python", file: f, dir: cwd}, true, true
			}
			return startHint{}, false, false // a tool, such as pip or venv
		case strings.HasPrefix(a, "-"):
			if a == "-c" {
				return startHint{}, false, false
			}
			continue
		case !strings.HasSuffix(a, ".py"):
			return startHint{}, false, false
		}
		if base := path.Base(a); base == "manage.py" {
			if !slices.Contains(args, "runserver") {
				return startHint{}, false, false
			}
			return p.fileHint("django", a, cwd)
		} else if base == "setup.py" {
			return startHint{}, false, false
		}
		return p.fileHint("python", a, cwd)
	}
	return startHint{}, false, false
}

func (p *project) fileHint(launcher, rel, cwd string) (startHint, bool, bool) {
	f := path.Join(cwd, rel)
	if path.IsAbs(rel) {
		f = path.Join(cwd, path.Base(rel)) // a container's path, such as /app/main.py
	}
	return startHint{launcher: launcher, file: f, dir: cwd}, p.set[f], true
}

func (p *project) moduleFile(mod, cwd, inPackage string) (string, bool) {
	base := path.Join(cwd, strings.ReplaceAll(mod, ".", "/"))
	for _, f := range []string{base + ".py", path.Join(base, inPackage)} {
		if p.set[f] {
			return f, true
		}
	}
	return "", false
}

func (p *project) toolHint(exe string, args []string, cwd, flaskApp string) (startHint, bool, bool) {
	none := startHint{}
	switch exe {
	case "streamlit":
		if len(args) < 2 || args[0] != "run" {
			return none, false, false
		}
		return p.fileHint("streamlit", firstArg(args[1:]), cwd)
	case "gradio":
		return p.fileHint("gradio", firstArg(args), cwd)
	case "fastapi":
		if len(args) == 0 || (args[0] != "run" && args[0] != "dev") {
			return none, false, false
		}
		if f := firstArg(args[1:]); f != "" {
			return p.fileHint("asgi", f, cwd)
		}
		for _, f := range []string{"main.py", "app.py", "api.py", "app/main.py", "app/app.py", "app/api.py"} {
			if p.set[path.Join(cwd, f)] {
				return p.fileHint("asgi", f, cwd)
			}
		}
		return none, false, true
	case "flask":
		if !slices.Contains(args, "run") {
			return none, false, false
		}
		target := cmp.Or(flagValue(args, "--app", "-A"), flaskApp, "app")
		mod, attr, _ := strings.Cut(strings.TrimSuffix(target, ".py"), ":")
		return p.moduleHint("wsgi", strings.ReplaceAll(strings.TrimPrefix(mod, "./"), "/", "."), attr, cwd)
	case "uvicorn", "hypercorn", "gunicorn", "waitress-serve":
		if dir := flagValue(args, "--chdir", "--app-dir"); dir != "" && p.dirs[path.Join(cwd, dir)] {
			cwd = path.Join(cwd, dir)
		}
		mod, attr, _ := strings.Cut(firstArg(args), ":")
		launcher := "wsgi"
		if exe == "uvicorn" || exe == "hypercorn" || strings.Contains(flagValue(args, "-k", "--worker-class"), "uvicorn") {
			launcher = "asgi"
		}
		mod = strings.TrimSuffix(mod, ".py")
		if strings.HasSuffix(mod, "wsgi") || strings.HasSuffix(mod, "asgi") {
			if manage := path.Join(cwd, "manage.py"); p.set[manage] {
				return startHint{launcher: "django", file: manage, dir: cwd}, true, true
			}
		}
		h, ok, isLaunch := p.moduleHint(launcher, mod, attr, cwd)
		h.factory = h.factory || slices.Contains(args, "--factory")
		return h, ok, isLaunch
	case "node", "nodemon", "tsx", "ts-node":
		if exe == "tsx" && len(args) > 0 && args[0] == "watch" {
			args = args[1:]
		}
		f := firstArg(args)
		if !jsSource.MatchString(f) {
			return none, false, false
		}
		return p.fileHint("node", f, cwd)
	case "npm", "yarn", "pnpm", "bun":
		return p.npmHint(exe, args, cwd)
	}
	return none, false, false
}

func (p *project) moduleHint(launcher, mod, attr, cwd string) (startHint, bool, bool) {
	if !moduleName.MatchString(mod) {
		return startHint{}, false, false
	}
	name, _, called := strings.Cut(attr, "(")
	if name != "" && !pyIdent.MatchString(name) {
		name = ""
	}
	f, ok := p.moduleFile(mod, cwd, "__init__.py")
	return startHint{launcher: launcher, file: f, dir: cwd, module: mod, attr: name, factory: called}, ok, true
}

func (p *project) npmHint(exe string, args []string, cwd string) (startHint, bool, bool) {
	if dir := flagValue(args, "--prefix", "--cwd", "-C", "--dir"); dir != "" && p.dirs[path.Join(cwd, dir)] {
		cwd = path.Join(cwd, dir)
	}
	var words []string
	for i := 0; i < len(args) && args[i] != "--"; i++ {
		if strings.HasPrefix(args[i], "-") {
			if slices.Contains([]string{"--prefix", "--cwd", "-C", "--dir", "-w", "--workspace", "--filter"}, args[i]) {
				i++
			}
			continue
		}
		words = append(words, args[i])
	}
	switch {
	case len(words) > 1 && (words[0] == "run" || words[0] == "run-script"):
		words = words[1:]
	case len(words) == 0 || (exe == "npm" && words[0] != "start"):
		return startHint{}, false, false
	}
	if !startScripts[words[0]] {
		return startHint{}, false, false
	}
	return startHint{launcher: "npm", dir: cwd, script: words[0]}, p.set[path.Join(cwd, "package.json")], true
}

func firstArg(args []string) string {
	for i := 0; i < len(args); i++ {
		if !strings.HasPrefix(args[i], "-") {
			return args[i]
		}
		if flagsWithValue[args[i]] {
			i++
		}
	}
	return ""
}

func flagValue(args []string, names ...string) string {
	for i, a := range args {
		for _, n := range names {
			if a == n && i+1 < len(args) {
				return args[i+1]
			}
			if v, ok := strings.CutPrefix(a, n+"="); ok && strings.HasPrefix(n, "--") {
				return v
			}
		}
	}
	return ""
}

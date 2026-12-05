package main

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// canon is a launch command reduced to what it starts, so equivalent commands
// compare equal. ml/manifestml/commands.py applies the same rules to labels;
// both are tested against ml/testdata/commands.json.
type canon struct {
	Launcher string
	Entry    string // repo-relative file, or package.json for package scripts
	Kind     string
	Mode     string // "dev" or "prod" where a framework has both
	Port     portUse
}

// portUse is the port and host a command sets, if any.
type portUse struct {
	Number int
	Var    string
	Host   string
}

func (c canon) key() string { return c.Launcher + " " + c.Entry + " " + c.Mode }

// repoFiles is what canonicalizing needs to know about a repo.
type repoFiles interface {
	has(rel string) bool
	script(dir, name string) (string, bool)
	mainFile(dir string) string
}

var (
	assignPattern  = regexp.MustCompile(`^[A-Za-z_]\w*=`)
	pythonExe      = regexp.MustCompile(`^(python(\d(\.\d+)?)?|py|pypy3?)$`)
	launchScript   = regexp.MustCompile(`^(start|dev|serve|server|preview|develop|prod|production)([:\-_].*)?$`)
	devScript      = regexp.MustCompile(`(^|[:\-_])(dev|develop)($|[:\-_])`)
	moduleName     = regexp.MustCompile(`^[A-Za-z_][\w.]*$`)
	djangoModule   = regexp.MustCompile(`(^|\.)(wsgi|asgi)$`)
	jsFile         = regexp.MustCompile(`\.[cm]?[jt]sx?$`)
	nodeTarget     = regexp.MustCompile(`^[\w./\\@-]+$`)
	runserverArg   = regexp.MustCompile(`^([\w.\[\]]+:)?(\d{2,5}|\$\{?\w+.*)$`)
	bindArg        = regexp.MustCompile(`^([^:$]*):(.+)$`)
	variableArg    = regexp.MustCompile(`^\$\{?([A-Za-z_]\w*)(?::?-(\d+))?\}?$`)
	windowsPath    = regexp.MustCompile(`([A-Za-z0-9_.])\\([A-Za-z0-9_.])`)
	hostArg        = regexp.MustCompile(`^[\w.:\[\]-]{1,60}$`)
	multiRunner    = regexp.MustCompile(`concurrently|npm-run-all|run-p`)
	wrappers       = set("sudo", "exec", "nohup", "npx", "bunx", "pnpx", "time", "dumb-init", "tini", "cross-env", "env", "--", "-y", "--yes")
	runners        = set("poetry", "pipenv", "uv", "rye", "hatch", "pdm")
	pythonServers  = set("uvicorn", "streamlit", "flask", "gunicorn", "hypercorn", "gradio", "waitress", "fastapi")
	pythonToolsMod = set("pip", "venv", "pytest", "unittest", "virtualenv", "pre_commit", "black", "build", "ensurepip")
	valueFlags     = set("-p", "--port", "-b", "--bind", "-w", "--workers", "-k", "--worker-class", "--host", "-h", "--hostname",
		"-t", "--timeout", "-c", "--config", "--chdir", "--app-dir", "--log-level", "--threads", "--env-file",
		"--reload-dir", "--server.port", "--server.address", "--prefix", "--cwd", "-C", "--dir", "--name", "-e",
		"--with", "--python", "--exec", "--watch", "--project", "--directory", "--worker-tmp-dir", "--settings",
		"--access-logfile", "--error-logfile", "--log-file", "--env", "-r", "--require", "--loader", "--import",
		"--keep-alive", "--server.headless", "-A", "--app")
	prefixFlags = set("--prefix", "--cwd", "-C", "--dir", "-w", "--workspace", "-F", "--filter")
)

func set(items ...string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, item := range items {
		m[item] = true
	}
	return m
}

// splitSegments splits a shell line on && ; || and |, outside quotes.
func splitSegments(line string) []string {
	var segs []string
	var cur strings.Builder
	var quote rune
	runes := []rune(line)
	for i, c := range runes {
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
			cur.WriteRune(c)
		case c == '"' || c == '\'':
			quote = c
			cur.WriteRune(c)
		case c == '&' && i+1 < len(runes) && runes[i+1] == '>':
			cur.WriteRune(c)
		case strings.ContainsRune(";|&", c):
			segs = append(segs, cur.String())
			cur.Reset()
		default:
			cur.WriteRune(c)
		}
	}
	segs = append(segs, cur.String())
	out := segs[:0]
	for _, s := range segs {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// tokens splits a segment into words as a POSIX shell would, dropping
// comments. A segment with an unclosed quote is split on spaces.
func tokens(seg string) []string {
	// Windows paths: their backslashes aren't escapes.
	seg = windowsPath.ReplaceAllString(seg, "$1/$2")
	var out []string
	var cur strings.Builder
	inWord := false
	runes := []rune(seg)
	for i := 0; i < len(runes); i++ {
		c := runes[i]
		switch c {
		case ' ', '\t', '\r', '\n':
			if inWord {
				out = append(out, cur.String())
				cur.Reset()
				inWord = false
			}
		case '#':
			// shlex ends the line at any unquoted #, even inside a word.
			if inWord {
				out = append(out, cur.String())
			}
			return out
		case '\\':
			if i+1 >= len(runes) {
				return strings.Fields(seg)
			}
			i++
			cur.WriteRune(runes[i])
			inWord = true
		case '\'', '"':
			inWord = true
			closed := false
			for i++; i < len(runes); i++ {
				if runes[i] == c {
					closed = true
					break
				}
				if c == '"' && runes[i] == '\\' && i+1 < len(runes) && (runes[i+1] == '"' || runes[i+1] == '\\') {
					i++
				}
				cur.WriteRune(runes[i])
			}
			if !closed {
				return strings.Fields(seg)
			}
		default:
			cur.WriteRune(c)
			inWord = true
		}
	}
	if inWord {
		out = append(out, cur.String())
	}
	return out
}

// norm resolves rel from cwd, or returns "" when it leaves the repository.
func norm(cwd, rel string) string {
	rel = strings.ReplaceAll(rel, "\\", "/")
	if strings.HasPrefix(rel, "/") {
		return ""
	}
	p := path.Join(cwd, rel)
	if p == "" {
		p = "."
	}
	if strings.HasPrefix(p, "..") || strings.HasPrefix(p, "/") {
		return ""
	}
	return p
}

type canonicalizer struct {
	repo   repoFiles
	strict bool // reject commands whose target isn't in the repo
}

// canonical finds the last launch command on line. When that one's target is
// missing, earlier commands were only steps before it, so there is no answer.
// Without strict, a command whose target is missing still gets a form.
func canonical(line, cwd string, repo repoFiles, strict bool) (canon, bool) {
	return canonicalizer{repo, strict}.line(line, cwd, 0)
}

func (z canonicalizer) line(line, cwd string, depth int) (canon, bool) {
	var result canon
	found := false
	for _, seg := range splitSegments(line) {
		toks := tokens(seg)
		if len(toks) == 2 && toks[0] == "cd" {
			if moved := norm(cwd, toks[1]); moved != "" {
				cwd = moved
			}
			continue
		}
		if c, ok := z.segment(toks, cwd, depth); ok {
			result, found = c, true
		} else if z.strict {
			if _, ok := (canonicalizer{z.repo, false}).segment(toks, cwd, depth); ok {
				result, found = canon{}, false
			}
		}
	}
	return result, found
}

func (z canonicalizer) segment(toks []string, cwd string, depth int) (canon, bool) {
	if depth > 4 {
		return canon{}, false
	}
	env := make(map[string]string)
unwrap:
	for len(toks) > 0 {
		t := toks[0]
		switch {
		case assignPattern.MatchString(t):
			k, v, _ := strings.Cut(t, "=")
			env[k] = v
			toks = toks[1:]
		case wrappers[t]:
			toks = toks[1:]
		case t == "export" || t == "set":
			return canon{}, false
		case runners[t] && len(toks) > 2 && toks[1] == "run":
			toks = toks[2:]
			for len(toks) > 0 && strings.HasPrefix(toks[0], "-") {
				if valueFlags[toks[0]] {
					toks = toks[min(2, len(toks)):]
				} else {
					toks = toks[1:]
				}
			}
			if len(toks) > 0 && strings.HasSuffix(toks[0], ".py") {
				toks = append([]string{"python"}, toks...) // uv and others run scripts directly
			}
		case slices.Contains([]string{"sh", "bash", "/bin/sh", "/bin/bash"}, t) && len(toks) > 2 && (toks[1] == "-c" || toks[1] == "-lc"):
			return z.line(toks[2], cwd, depth+1)
		default:
			break unwrap
		}
	}
	if len(toks) == 0 {
		return canon{}, false
	}
	exe := strings.TrimSuffix(path.Base(strings.ReplaceAll(toks[0], "\\", "/")), ".exe")
	args := toks[1:]
	var c canon
	var ok bool
	portDone := false
	switch exe {
	case "streamlit", "gradio", "uvicorn", "hypercorn", "gunicorn", "waitress-serve", "flask", "fastapi":
		c, ok = z.pythonTool(exe, args, cwd, env)
	case "django-admin":
		if slices.Contains(args, "runserver") {
			c, ok = canon{Launcher: "django", Entry: norm(cwd, "manage.py"), Kind: "python"}, true
		}
	case "manage.py":
		if slices.Contains(args, "runserver") {
			c, ok = z.python(append([]string{"manage.py"}, args...), cwd, env)
		}
	case "node", "nodemon", "tsx", "ts-node", "ts-node-dev", "bun", "deno":
		c, ok, portDone = z.node(exe, args, cwd, depth)
	case "npm", "yarn", "pnpm":
		c, ok, portDone = z.npm(exe, args, cwd, depth)
	case "next", "vite", "react-scripts", "electron":
		c, ok = jsTool(exe, args, cwd)
	case "serve", "http-server", "live-server":
		root := firstArg(args)
		if root == "" {
			root = "."
		}
		c, ok = canon{Launcher: "static-server", Entry: norm(cwd, root), Kind: "static"}, true
	default:
		if pythonExe.MatchString(exe) {
			c, ok = z.python(args, cwd, env)
		}
	}
	if !ok || c.Entry == "" || (z.strict && !targetExists(c, z.repo)) {
		return canon{}, false
	}
	if !portDone {
		c.Port = portOf(args, env, c.Launcher)
	}
	return c, true
}

// targetExists reports whether a command's target is in the repo.
func targetExists(c canon, repo repoFiles) bool {
	return c.Launcher == "static-server" || repo.has(c.Entry)
}

// firstArg is the first positional argument, skipping flags and their values.
func firstArg(args []string) string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
		case strings.HasPrefix(a, "-"):
			if valueFlags[a] {
				i++
			}
		default:
			return a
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
			if strings.HasPrefix(n, "--") && strings.HasPrefix(a, n+"=") {
				return a[len(n)+1:]
			}
		}
	}
	return ""
}

// modulePath is the file a dotted module names, or its most likely path.
// initFile is what a package starts with: __main__ under "python -m".
func (z canonicalizer) modulePath(mod, cwd, initFile string) string {
	base := norm(cwd, strings.ReplaceAll(mod, ".", "/"))
	if base == "" {
		return ""
	}
	for _, p := range []string{base + ".py", base + "/" + initFile} {
		if z.repo.has(p) {
			return p
		}
	}
	return base + ".py"
}

func (z canonicalizer) python(args []string, cwd string, env map[string]string) (canon, bool) {
	for i, a := range args {
		switch {
		case a == "-m" && i+1 < len(args):
			mod, rest := args[i+1], args[i+2:]
			switch {
			case mod == "http.server":
				return canon{Launcher: "static-server", Entry: norm(cwd, "."), Kind: "static"}, true
			case mod == "waitress":
				return z.pythonTool("waitress-serve", rest, cwd, env)
			case pythonServers[mod]:
				return z.pythonTool(mod, rest, cwd, env)
			case pythonToolsMod[mod]:
				return canon{}, false
			}
			return canon{Launcher: "python", Entry: z.modulePath(mod, cwd, "__main__.py"), Kind: "python"}, true
		case a == "-c":
			return canon{}, false
		case strings.HasPrefix(a, "-"):
			continue
		case !strings.HasSuffix(a, ".py"):
			return canon{}, false
		}
		launcher := "python"
		switch path.Base(a) {
		case "manage.py":
			if !slices.Contains(args, "runserver") {
				return canon{}, false
			}
			launcher = "django"
		case "setup.py", "get-pip.py":
			return canon{}, false
		}
		return canon{Launcher: launcher, Entry: norm(cwd, a), Kind: "python"}, true
	}
	return canon{}, false
}

func (z canonicalizer) firstExisting(cwd, fallback string, names ...string) string {
	for _, n := range names {
		if p := norm(cwd, n); z.repo.has(p) {
			return p
		}
	}
	return norm(cwd, fallback)
}

func (z canonicalizer) pythonTool(exe string, args []string, cwd string, env map[string]string) (canon, bool) {
	switch exe {
	case "streamlit":
		if len(args) == 0 || args[0] != "run" {
			return canon{}, false
		}
		target := firstArg(args[1:])
		return canon{Launcher: "streamlit", Entry: norm(cwd, target), Kind: "python"}, target != ""
	case "gradio":
		target := firstArg(args)
		return canon{Launcher: "gradio", Entry: norm(cwd, target), Kind: "python"}, strings.HasSuffix(target, ".py")
	case "fastapi":
		if len(args) == 0 || (args[0] != "run" && args[0] != "dev") {
			return canon{}, false
		}
		entry := z.firstExisting(cwd, "main.py", "main.py", "app.py", "api.py", "app/main.py", "app/app.py", "app/api.py")
		if target := firstArg(args[1:]); target != "" {
			entry = norm(cwd, target)
		}
		return canon{Launcher: "asgi", Entry: entry, Kind: "python"}, true
	case "flask":
		if !slices.Contains(args, "run") {
			return canon{}, false
		}
		app := flagValue(args, "--app", "-A")
		if app == "" {
			app = env["FLASK_APP"]
		}
		app, _, _ = strings.Cut(app, ":")
		entry := ""
		switch {
		case app == "":
			entry = z.firstExisting(cwd, "app.py", "wsgi.py", "app.py")
		case strings.HasSuffix(app, ".py"):
			entry = norm(cwd, app)
		default:
			entry = z.modulePath(app, cwd, "__init__.py")
		}
		return canon{Launcher: "flask", Entry: entry, Kind: "python"}, true
	}
	// uvicorn, hypercorn, gunicorn, waitress-serve
	if dir := flagValue(args, "--chdir", "--app-dir"); dir != "" {
		if moved := norm(cwd, dir); moved != "" {
			cwd = moved
		}
	}
	mod := firstArg(args)
	if i := strings.IndexAny(mod, ":("); i >= 0 {
		mod = mod[:i]
	}
	mod = strings.TrimSuffix(mod, ".py")
	if !moduleName.MatchString(mod) {
		return canon{}, false
	}
	if manage := norm(cwd, "manage.py"); djangoModule.MatchString(mod) && z.repo.has(manage) {
		return canon{Launcher: "django", Entry: manage, Kind: "python"}, true
	}
	launcher := "gunicorn"
	if exe == "uvicorn" || exe == "hypercorn" || strings.Contains(flagValue(args, "-k", "--worker-class"), "uvicorn") {
		launcher = "asgi"
	}
	return canon{Launcher: launcher, Entry: z.modulePath(mod, cwd, "__init__.py"), Kind: "python"}, true
}

// nodeFile follows Node's own resolution of a script argument.
func (z canonicalizer) nodeFile(rel, cwd string) string {
	p := norm(cwd, rel)
	if p == "" {
		return ""
	}
	if rel == "." || rel == "./" {
		if m := z.repo.mainFile(p); m != "" && m != "." && m != "./" {
			return z.nodeFile(m, p)
		}
		return norm(p, "index.js")
	}
	for _, c := range []string{p, p + ".js", p + ".mjs", p + ".ts", p + "/index.js", p + "/index.ts"} {
		if z.repo.has(c) {
			return c
		}
	}
	return p
}

// node's last result reports whether the port is already filled in.
func (z canonicalizer) node(exe string, args []string, cwd string, depth int) (c canon, ok, portDone bool) {
	switch exe {
	case "deno":
		return canon{}, false, false
	case "bun":
		if len(args) == 0 || (args[0] != "run" && args[0] != "start" && args[0] != "dev") {
			return canon{}, false, false
		}
		rest := args
		if args[0] == "run" {
			rest = args[1:]
		}
		if target := firstArg(rest); jsFile.MatchString(target) {
			return canon{Launcher: "node", Entry: z.nodeFile(target, cwd), Kind: "node"}, true, false
		}
		return z.npm("npm", append([]string{"run"}, rest...), cwd, depth)
	case "tsx":
		if len(args) > 0 && args[0] == "watch" {
			args = args[1:]
		}
	case "node":
		for _, a := range args {
			if a == "-e" || a == "-v" || a == "--version" || a == "--test" {
				return canon{}, false, false
			}
		}
	}
	target := firstArg(args)
	if target == "" {
		if exe != "nodemon" {
			return canon{}, false, false
		}
		target = "."
	}
	if !nodeTarget.MatchString(target) {
		return canon{}, false, false
	}
	return canon{Launcher: "node", Entry: z.nodeFile(target, cwd), Kind: "node"}, true, false
}

func (z canonicalizer) npm(exe string, args []string, cwd string, depth int) (c canon, ok, portDone bool) {
	if dir := flagValue(args, "--prefix", "--cwd", "-C", "--dir"); dir != "" {
		if moved := norm(cwd, dir); moved != "" {
			cwd = moved
		}
	}
	var words []string
	for i := 0; i < len(args) && args[i] != "--"; i++ {
		if strings.HasPrefix(args[i], "-") {
			if prefixFlags[args[i]] {
				i++
			}
			continue
		}
		words = append(words, args[i])
	}
	switch {
	case len(words) > 0 && (words[0] == "run" || words[0] == "run-script"):
		words = words[1:]
	case exe == "npm" && len(words) > 0 && words[0] != "start":
		return canon{}, false, false
	case len(words) > 0 && (words[0] == "exec" || words[0] == "dlx"):
		c, ok = z.segment(words[1:], cwd, depth+1)
		return c, ok, true
	}
	if len(words) == 0 || !launchScript.MatchString(words[0]) {
		// yarn and pnpm run binaries directly: "pnpm next dev".
		if exe != "npm" && len(words) > 0 && slices.Contains([]string{"next", "vite", "react-scripts", "nodemon"}, words[0]) {
			c, ok = z.segment(words, cwd, depth+1)
			return c, ok, true
		}
		return canon{}, false, false
	}
	name := words[0]
	body, exists := z.repo.script(cwd, name)
	if !exists && z.strict {
		return canon{}, false, false
	}
	if exists && !multiRunner.MatchString(body) {
		if inner, found := (canonicalizer{z.repo, true}).line(body, cwd, depth+1); found {
			return inner, true, true
		}
	}
	mode := "prod"
	if devScript.MatchString(name) {
		mode = "dev"
	}
	return canon{Launcher: "npm", Entry: norm(cwd, "package.json"), Kind: "node", Mode: mode}, true, false
}

func jsTool(exe string, args []string, cwd string) (canon, bool) {
	sub := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub = args[0]
	}
	c := canon{Launcher: exe, Entry: norm(cwd, "package.json"), Kind: "node", Mode: "dev"}
	switch exe {
	case "next":
		if sub == "start" {
			c.Mode = "prod"
		}
		return c, sub == "" || sub == "dev" || sub == "start"
	case "vite":
		if sub == "preview" {
			c.Mode = "prod"
		}
		return c, sub == "" || sub == "dev" || sub == "serve" || sub == "preview"
	case "react-scripts":
		c.Launcher = "cra"
		return c, sub == "start"
	}
	c.Mode = ""
	return c, true
}

func portOf(args []string, env map[string]string, launcher string) portUse {
	var out portUse
	raw := flagValue(args, "--port", "--server.port", "-p")
	bind := flagValue(args, "--bind", "-b")
	if launcher == "django" {
		for _, a := range args {
			if runserverArg.MatchString(a) {
				bind = a
				if !strings.Contains(a, ":") {
					bind = ":" + a
				}
			}
		}
	}
	if m := bindArg.FindStringSubmatch(bind); m != nil {
		out.Host = m[1]
		if raw == "" {
			raw = m[2]
		}
	}
	if raw == "" {
		raw = env["PORT"]
	}
	if m := variableArg.FindStringSubmatch(raw); m != nil {
		out.Var, raw = m[1], m[2]
	}
	if n, err := strconv.Atoi(raw); err == nil && n > 0 && n < 65536 {
		out.Number = n
	}
	if h := flagValue(args, "--host", "--server.address", "--hostname"); h != "" {
		out.Host = h
	}
	if !hostArg.MatchString(out.Host) {
		out.Host = ""
	}
	return out
}

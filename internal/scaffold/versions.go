package scaffold

import (
	"path"
	"regexp"
	"strconv"
	"strings"
)

var (
	requiresPython = regexp.MustCompile(`(?m)^[ \t]*requires-python[ \t]*=[ \t]*["']([^"'\n]*)["']`)
	poetryTable    = regexp.MustCompile(`(?m)^\[tool\.poetry\.dependencies\][ \t]*$`)
	tableHeader    = regexp.MustCompile(`(?m)^\[`)
	poetryPython   = regexp.MustCompile(`(?m)^python[ \t]*=[ \t]*["']([^"'\n]*)["']`)
	pythonClause   = regexp.MustCompile(`(>=|<=|==|~=|\^|~|>|<|!=)?[ \t]*v?3(?:\.(\d{1,2}))?`)
	exactPython    = regexp.MustCompile(`^(?:c?python-)?(3\.\d{1,2})(?:\.\d+)?\s*$`)
	exactNode      = regexp.MustCompile(`^v?([1-9]\d?)(?:\.\d+){0,2}\s*$`)
	toolVersions   = regexp.MustCompile(`(?m)^(python|nodejs)[ \t]+(?:(3\.\d{1,2})|(\d{2}))`)
)

// poetryDependencies is the [tool.poetry.dependencies] table of a
// pyproject.toml: from its header to the next table's. Brackets inside it,
// such as extras = ["a"], don't end it; only a line starting with [ does.
func poetryDependencies(text string) string {
	start := poetryTable.FindStringIndex(text)
	if start == nil {
		return ""
	}
	rest := text[start[1]:]
	if end := tableHeader.FindStringIndex(rest); end != nil {
		rest = rest[:end[0]]
	}
	return rest
}

// pythonVersion is the Python version the project in req's folder asks for,
// and whether that's more than a default.
func (p *project) pythonVersion(req string) (string, bool) {
	dir := "."
	if req != "" {
		dir = path.Dir(req)
	}
	if p.rules.has(RuleVersionFiles) {
		for _, d := range []string{dir, "."} {
			for _, name := range []string{".python-version", "runtime.txt"} {
				first, _, _ := strings.Cut(strings.TrimSpace(string(p.read(path.Join(d, name)))), "\n")
				if m := exactPython.FindStringSubmatch(first); m != nil {
					return m[1], true
				}
			}
			for _, m := range toolVersions.FindAllStringSubmatch(string(p.read(path.Join(d, ".tool-versions"))), -1) {
				if m[1] == "python" && m[2] != "" {
					return m[2], true
				}
			}
		}
	}
	if p.rules.has(RulePythonVersion) {
		for _, d := range []string{dir, "."} {
			text := pyCode(string(p.read(path.Join(d, "pyproject.toml"))))
			for _, m := range [][]string{requiresPython.FindStringSubmatch(text), poetryPython.FindStringSubmatch(poetryDependencies(text))} {
				if m != nil {
					if v, ok := pickPython(m[1]); ok {
						return v, true
					}
				}
			}
		}
	}
	return defaultPython, false
}

// nodeVersion is the Node version the package in dir asks for.
func (p *project) nodeVersion(dir string, pkg packageJSON) string {
	if p.rules.has(RuleVersionFiles) {
		for _, d := range []string{dir, "."} {
			for _, name := range []string{".nvmrc", ".node-version"} {
				if m := exactNode.FindStringSubmatch(strings.TrimSpace(string(p.read(path.Join(d, name))))); m != nil {
					return m[1]
				}
			}
			for _, m := range toolVersions.FindAllStringSubmatch(string(p.read(path.Join(d, ".tool-versions"))), -1) {
				if m[1] == "nodejs" && m[3] != "" {
					return m[3]
				}
			}
		}
	}
	return majorVersion(pkg.Engines["node"], defaultNode)
}

// pickPython chooses a version a requirement such as ">=3.10,<3.13" allows:
// the default if it's allowed, or else the nearest one that is.
func pickPython(spec string) (string, bool) {
	low, high, found := 0, 99, false
	for clause := range strings.SplitSeq(spec, ",") {
		m := pythonClause.FindStringSubmatch(strings.TrimSpace(clause))
		if m == nil {
			continue
		}
		n, err := strconv.Atoi(m[2])
		if err != nil {
			continue // only "3"
		}
		switch m[1] {
		case ">=", "^":
			low, found = max(low, n), true
		case ">":
			low, found = max(low, n+1), true
		case "<":
			high, found = min(high, n-1), true
		case "<=":
			high, found = min(high, n), true
		case "~=":
			// ~=3.10 allows 3.11; ~=3.10.1 doesn't.
			low, found = max(low, n), true
			if strings.Count(clause, ".") > 1 {
				high = min(high, n)
			}
		case "!=":
		default:
			low, high, found = max(low, n), min(high, n), true
		}
	}
	if !found || low > high {
		return "", false
	}
	def, _ := strconv.Atoi(strings.TrimPrefix(defaultPython, "3."))
	return "3." + strconv.Itoa(min(max(def, low), high)), true
}

package scaffold

// Rules chooses which detection rules run. Detect uses all of them;
// cmd/cubby-eval turns them off one at a time to measure what each is worth.
// None is the detector as it was before they were added.
type Rules uint

// Rule families.
const (
	RuleImports       Rules = 1 << iota // Python entry: the file that imports the framework
	RuleDjango                          // manage.py runserver
	RuleGradio                          // Gradio apps
	RuleSubfolders                      // look below the root, not only in a few usual folders
	RuleHiddenPython                    // a root package.json doesn't hide a Python app
	RuleNpmDev                          // "npm run dev" without a start script; Vite's port flag
	RuleNodeEntry                       // without scripts, the file that starts a server
	RulePythonVersion                   // pyproject.toml's requires-python
	RuleVersionFiles                    // .python-version, runtime.txt, .nvmrc
	RuleDockerfile                      // what a Dockerfile starts
	RuleProcfile                        // what a Procfile starts
	RuleREADME                          // what the README says to run
	RuleNoPlaceholder                   // say what's missing rather than invent it
	RuleNotOneApp                       // flag libraries and projects with several services
	RuleRunFilesFirst                   // run files come before the code, rather than after
	allRulesEnd
)

// Sets of rules.
const (
	AllRules Rules = allRulesEnd - 1
	// RunFileRules read the files the evaluation's labels come from, so they
	// can't be scored on those labels.
	RunFileRules = RuleVersionFiles | RuleDockerfile | RuleProcfile | RuleREADME | RuleRunFilesFirst
)

// RuleNames names each rule family, in order.
var RuleNames = []string{"imports", "django", "gradio", "subfolders", "hidden-python", "npm-dev", "node-entry", "requires-python",
	"version-files", "dockerfile", "procfile", "readme", "no-placeholder", "not-one-app", "run-files-first"}

func (r Rules) has(rule Rules) bool { return r&rule != 0 }

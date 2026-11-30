package scaffold

import (
	"path/filepath"
	"regexp"
	"testing"
)

func TestRunFiles(t *testing.T) {
	for _, c := range []struct {
		name  string
		rule  Rules
		files map[string]string
		want  string
	}{
		{"dockerfile exec form", RuleDockerfile, map[string]string{"Dockerfile": "FROM python\nCOPY srv /app\nCMD [\"uvicorn\", \"web:api\", \"--host\", \"0.0.0.0\", \\\n \"--port\", \"80\"]\n", "srv/web.py": ""}, "cd srv && python -m uvicorn web:api --port $CUBBY_PORT"},
		{"last stage wins", RuleDockerfile, map[string]string{"Dockerfile": "FROM node\nCMD node a.js\nFROM python\nENTRYPOINT [\"streamlit\", \"run\"]\nCMD [\"b.py\"]\n", "a.js": "", "b.py": "import streamlit"}, "streamlit run b.py --server.port $CUBBY_PORT --server.address localhost --server.headless true"},
		{"shell form", RuleDockerfile, map[string]string{"Dockerfile": "FROM python\nCMD [\"sh\", \"-c\", \"python manage.py migrate && python manage.py runserver 0.0.0.0:8000\"]\n", "manage.py": ""}, "python manage.py runserver localhost:$CUBBY_PORT --noreload"},
		{"procfile", RuleProcfile, map[string]string{"Procfile": "worker: python w.py\nweb: gunicorn -b 0.0.0.0:$PORT 'pkg.site:make()'\n", "pkg/site.py": ""}, "flask --app pkg.site run --port $CUBBY_PORT"},
		{"readme block after cd", RuleREADME, map[string]string{"README.md": "```bash\n$ git clone x && cd x\n$ cd ui\n$ npm run dev\n```\n", "ui/package.json": `{"scripts": {"dev": "next dev"}}`}, "cd ui && npm run dev"},
		{"readme prefers a server", RuleREADME, map[string]string{"README.md": "Run `python job.py`, then `poetry run streamlit run ui.py`.\n", "job.py": "", "ui.py": ""}, "streamlit run ui.py --server.port $CUBBY_PORT --server.address localhost --server.headless true"},
		{"hugging face", RuleREADME, map[string]string{"README.md": "---\nsdk: gradio\napp_file: 'go.py'\n---\n", "go.py": ""}, "python go.py"},
		{"nothing in the project", RuleREADME, map[string]string{"README.md": "```\npython ../../etc/x.py\nuvicorn missing:app\npython -c 'import os'\npip install x\n```\n", "app.py": "import streamlit"}, "streamlit run app.py --server.port $CUBBY_PORT --server.address localhost --server.headless true"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			for path, content := range c.files {
				write(t, filepath.Join(dir, filepath.FromSlash(path)), content)
			}
			d := DetectWith(dir, "john", AllRules&^RunFileRules|c.rule|RuleRunFilesFirst)
			if d.Run != c.want {
				t.Errorf("Run = %q, want %q", d.Run, c.want)
			}
			assertSound(t, d)
		})
	}
}

func FuzzRunFiles(f *testing.F) {
	f.Add("FROM a\nCMD [\"uvicorn\", \"app:app\"]", "web: gunicorn app:app", "```sh\ncd src && python app.py\n```")
	f.Add("FROM a\nENTRYPOINT [\"sh\",\"-c\",\"x\"]\nCMD y \\\n", "web:", "---\nsdk: gradio\napp_file: ../x\n---\n")
	f.Add("ENV FLASK_APP=$(x)\nCMD flask run", "web: FLASK_APP=app.py flask run", "`uv run --with a app.py` `npm --prefix src run dev`")
	f.Fuzz(func(t *testing.T, docker, proc, readme string) {
		files := map[string]string{"Dockerfile": docker, "Procfile": proc, "README.md": readme, "src/app.py": "x = 1", "app.py": "import flask", "src/package.json": "{}", "manage.py": "#"}
		for _, rule := range []Rules{RuleDockerfile, RuleProcfile, RuleREADME} {
			d := memProject(files, AllRules&^RunFileRules|rule|RuleRunFilesFirst).draft("app", "john")
			assertSound(t, d)
			// Whatever the files say, a command only ever names what's here.
			if d.RunFrom != "" && !draftedCommand.MatchString(d.Run) {
				t.Errorf("text from a run file reached the command: %q", d.Run)
			}
		}
	})
}

var draftedCommand = regexp.MustCompile(`^(cd src && )?(python (src/)?(app|manage)\.py|python manage\.py runserver localhost:\$CUBBY_PORT --noreload|streamlit run (src/)?(app|manage)\.py --server\.port \$CUBBY_PORT --server\.address localhost --server\.headless true|python -m uvicorn (src\.)?(app|manage):[A-Za-z_]\w*( --factory)? --port \$CUBBY_PORT|flask --app (src\.)?(app|manage)(:[A-Za-z_]\w*)? run --port \$CUBBY_PORT|npm (run (dev|start|serve|preview)|start)( -- --port \$CUBBY_PORT --strictPort)?|node index\.js|npx vite preview --port \$CUBBY_PORT --strictPort)$`)

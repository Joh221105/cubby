"""Builds the withheld view: a repo with every label source removed."""
import hashlib
import json
import os
import re
import shutil

from . import extract, labels, tree as T

_DOCS = re.compile(r"\.(md|markdown|rst|mdx|adoc)$|(^|/)readme[^/]*$", re.I)
# Files that say how to run, build, deploy, or develop a project.
_RUN_FILES = re.compile(
    r"(^|/)(dockerfile[^/]*|[^/]*\.dockerfile|containerfile|(docker-)?compose[^/]*\.ya?ml|procfile[^/]*|runtime\.txt|\.dockerignore|"
    r"\.python-version|\.nvmrc|\.node-version|\.tool-versions|mise\.toml|\.mise\.toml|"
    r"[^/]*\.(sh|bash|zsh|fish|bat|cmd|ps1|command|service|desktop|spec|tf|iml)|[^/]*\.conf|"
    r"makefile|gnumakefile|[^/]*\.mk|[^/]*\.just|justfile|\.justfile|\.cursorrules|\.windsurfrules|[^/]*\.service\.example|taskfile\.ya?ml|noxfile\.py|tox\.ini|fabfile\.py|"
    r"(render|fly|railway|app|cloudbuild|netlify|vercel|heroku|now|captain-definition|nixpacks|koyeb|zeabur|mprocs|process-compose|"
    r"azure-pipelines|bitbucket-pipelines|\.gitlab-ci|\.travis|appveyor|buildspec|amplify|service|deployment|docker-bake|smithery|glama)"
    r"[^/]*\.(ya?ml|json|toml|hcl)|captain-definition|ecosystem\.config\.[cm]?js|nodemon\.json|\.replit|replit\.nix|flake\.nix|"
    r"pinokio\.js(on)?|\.env[^/]*|jenkinsfile|vagrantfile|pm2[^/]*\.json)$"
    r"|(^|/)(\.github|\.gitlab|\.circleci|\.devcontainer|\.vscode|\.idea|\.claude|\.cursor|\.ebextensions|\.streamlit|\.run|k8s|kubernetes)/", re.I)
_TEXT_DOCS = re.compile(r"\.(txt|text|ipynb|pdf|docx?|html?\.md|log)$", re.I)
_DEPENDENCIES = re.compile(r"(^|/)(requirements[^/]*|constraints[^/]*|[^/]*requirements|dev|prod|base|common)\.txt$|(^|/)requirements/[^/]+\.txt$", re.I)


def withheld_content(path, data, dropped):
    """The bytes a predictor may see for path, or None to drop the file."""
    if path in dropped or _RUN_FILES.search(path):
        return _title(data) if path == "README.md" else None
    if _TEXT_DOCS.search(path) and not _DEPENDENCIES.search(path):
        return None
    if _DOCS.search(path):
        return _title(data) if path == "README.md" else None
    if T.basename(path) == "package.json":
        try:
            pkg = json.loads(data.decode("utf-8-sig"))
        except (ValueError, RecursionError):
            return b"{}"
        if not isinstance(pkg, dict):
            return b"{}"
        pkg.pop("scripts", None)
        pkg.pop("engines", None)
        return json.dumps(pkg, indent=2).encode()
    return data


def _title(data):
    """Only the first heading survives: Detect names the app after it."""
    m = re.search(r"^#\s+.+$", data.decode("utf-8", "replace"), re.M)
    return (m.group(0) + "\n").encode() if m else b""


def build(asis, dest, dropped):
    """Builds the view at dest, unless it was already built the same way."""
    stamp = dest + ".stamp"
    with open(__file__, "rb") as f:
        want = hashlib.sha256(f.read() + json.dumps(sorted(dropped)).encode()).hexdigest()
    if os.path.isdir(dest) and os.path.exists(stamp):
        with open(stamp) as f:
            if f.read() == want:
                return
    if os.path.isdir(dest):
        shutil.rmtree(dest)
    os.makedirs(dest, mode=0o700)
    dropped = set(dropped)
    for rel in extract.list_files(asis):
        with open(os.path.join(asis, rel), "rb") as f:
            data = withheld_content(rel, f.read(), dropped)
        if data is not None:
            extract.write_new(dest, rel.split("/"), data)
    with open(stamp, "w") as f:
        f.write(want)


_SOURCE = re.compile(r"\.(py|pyi|js|mjs|cjs|jsx|ts|tsx|vue|svelte|java|go|rs|rb|php|css|scss|html?)$", re.I)
_LAUNCH = re.compile(r"\b(streamlit run|uvicorn|gunicorn|hypercorn|waitress-serve|fastapi (run|dev)|flask|gradio|python3?|uv run|node|nodemon|tsx|ts-node|npx)\b", re.I)
_SCRIPT_RUN = re.compile(r"\b(npm|yarn|pnpm|bun)( run)? (start|dev|serve|preview)\b|\b(next|vite) (dev|start|preview)\b", re.I)


def leaks(t, entry):
    """Files in a withheld view that still say how entry is launched.

    A leak is one line holding a launch word and the entry file (or its dotted
    module). It is a generous test: it also counts a comment in the source.
    """
    if T.basename(entry) == "package.json":
        wanted, word = None, _SCRIPT_RUN
    else:
        stem = entry.rsplit(".", 1)[0]
        if T.basename(stem) == "__init__":
            stem = T.dirname(entry)
        # app/main.py is named as "main.py", "app.main:app", or "-m app.main".
        # The folder a command runs in is unknown, so any tail of it counts.
        parts = stem.split("/")
        dotted = "|".join(re.escape(".".join(parts[i:])) for i in range(len(parts)))
        wanted = re.compile(r"(?<!\w)%s(?!\w)|(?<!\w)(?:%s):\w|-m (?:%s)(?![\w.])" % (re.escape(T.basename(entry)), dotted, dotted))
        word = _LAUNCH
    out = []
    for f in t.files:
        if f == "package.json" and wanted is None:
            continue
        if f.endswith(("-lock.json", ".lock", "pnpm-lock.yaml", ".svg", ".csv")) or (wanted is None and _SOURCE.search(f)):
            continue
        text = t.text(f, 300_000)
        if any(len(line) < 400 and word.search(line) and (wanted is None or wanted.search(line)) for line in text.splitlines()):
            out.append((f, bool(_SOURCE.search(f))))
    return out


def forbidden(root):
    """Label sources still visible in a withheld view; must be empty."""
    t = T.Tree(root)
    bad = [f for f in t.files if _RUN_FILES.search(f) or labels.is_dockerfile(f) or (_TEXT_DOCS.search(f) and not _DEPENDENCIES.search(f))]
    for f in t.files:
        if T.basename(f) == "package.json" and ({"scripts", "engines"} & set(t.json(f))):
            bad.append(f)
        if f == "README.md" and len(t.text(f).strip().splitlines()) > 1:
            bad.append(f)
        elif f != "README.md" and _DOCS.search(f):
            bad.append(f)
    return bad

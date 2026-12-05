"""Derived features, computed only from the withheld view.

Paths, counts, and flags; no file contents are kept.
"""
import re

from . import tree as T

ENTRY_NAMES = ["app", "main", "streamlit_app", "server", "run", "wsgi", "asgi", "manage", "index", "home", "demo", "webui", "api", "__main__"]
MAX_CANDIDATES = 80


def candidates(t):
    """Files that could be launched, with the signals a ranker would use."""
    out = []
    for f in T.app_python_files(t):
        text = t.text(f)
        imports = T.py_imports(text)
        name = T.basename(f)[:-3].lower()
        out.append({
            "path": f, "lang": "python", "depth": T.depth(f), "name": name if name in ENTRY_NAMES else "other",
            "lines_log2": len(text.splitlines()).bit_length(),
            "main_guard": bool(re.search(r"^if\s+__name__\s*==", text, re.M)),
            "imports": sorted(imports & set(T.PY_FRAMEWORKS + ("uvicorn",))),
            "app_object": bool(re.search(r"^\w+\s*(?::\s*\w+\s*)?=\s*(FastAPI|Flask|Starlette)\(", text, re.M)),
            "runs_server": bool(re.search(r"\b(uvicorn\.run|\.launch\(|app\.run\(|serve\()", text)),
            "set_page_config": "set_page_config" in text,
        })
    for f in t.files:
        if re.search(r"\.(js|mjs|cjs|ts)$", f) and T.depth(f) <= 3 and not re.search(r"(^|/)(tests?|docs|public|static|dist)/|\.(config|test|spec|d)\.", f):
            text = t.text(f)
            if re.search(r"\.listen\(|createServer\(", text):
                out.append({"path": f, "lang": "js", "depth": T.depth(f),
                            "name": T.basename(f).split(".")[0].lower() if T.basename(f).split(".")[0].lower() in ENTRY_NAMES else "other",
                            "listens": True, "express": "express" in text})
    out.sort(key=lambda c: (c["depth"], c["path"]))
    return out[:MAX_CANDIDATES]


def features(t):
    dep_files = [f for f in t.files if T.basename(f) in ("requirements.txt", "pyproject.toml", "Pipfile", "setup.py", "environment.yml", "uv.lock", "poetry.lock") and T.depth(f) <= 2]
    pkgs = [T.join(d, "package.json") for d in T.package_dirs(t)]
    known = ("next", "vite", "express", "react-scripts", "electron", "react", "vue", "svelte", "fastify", "koa", "astro", "nodemon")
    return {
        "files": len(t.files),
        "frameworks": sorted(T.frameworks(t)),
        "dependency_files": dep_files[:20],
        "package_files": pkgs[:20],
        "package_deps": sorted({d for p in pkgs for d in T.dependencies(t, T.dirname(p)) if d in known}),
        "lockfiles": sorted({T.basename(f) for f in t.files if T.basename(f) in ("package-lock.json", "yarn.lock", "pnpm-lock.yaml", "bun.lockb", "bun.lock")}),
        "has": {name: name in t.set for name in ("manage.py", "index.html", "app.py", "main.py", "server.js", "index.js", "wsgi.py", "Makefile")},
        "reads_port_env": sorted({m for f in t.files if T.depth(f) <= 4 and re.search(r"\.(py|js|ts|mjs|cjs)$", f)
                                  for m in re.findall(r"(?:process\.env\.|environ\.get\(['\"]|environ\[['\"]|getenv\(['\"])([A-Z_]*PORT)\b", t.text(f))}),
        "candidates": candidates(t),
    }

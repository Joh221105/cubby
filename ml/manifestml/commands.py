"""Turns launch commands into a canonical form, so equivalent ones compare equal.

cmd/cubby-eval/command.go implements the same rules for predictions. Both sides
are tested against ml/testdata/commands.json; change them together.
"""
import posixpath
import re
import shlex

# Launchers with a first-class port flag, and the environment variables they
# also honor.
PORT_MODES = {
    "streamlit": ["flag", "env:STREAMLIT_SERVER_PORT"],
    "asgi": ["flag", "env:UVICORN_PORT"],
    "flask": ["flag", "env:FLASK_RUN_PORT"],
    "gunicorn": ["flag", "env:PORT"],
    "django": ["flag"],
    "next": ["flag", "env:PORT"],
    "vite": ["flag"],
    "cra": ["env:PORT"],
    "gradio": ["env:GRADIO_SERVER_PORT"],
}
WEB = {"streamlit", "asgi", "flask", "gunicorn", "django", "gradio", "next", "vite", "cra", "static-server"}
PACKAGE_LAUNCHERS = {"next", "vite", "cra", "npm", "electron"}

_ASSIGN = re.compile(r"^[A-Za-z_]\w*=")
_PYTHON = re.compile(r"^(python(\d(\.\d+)?)?|py|pypy3?)(\.exe)?$")
_LAUNCH_SCRIPT = re.compile(r"^(start|dev|serve|server|preview|develop|prod|production)([:\-_].*)?$")
_WRAPPERS = {"sudo", "exec", "nohup", "npx", "bunx", "pnpx", "time", "dumb-init", "tini", "cross-env", "env", "--", "-y", "--yes"}
_RUNNERS = {"poetry", "pipenv", "uv", "rye", "hatch", "pdm"}
_VALUE_FLAGS = {
    "-p", "--port", "-b", "--bind", "-w", "--workers", "-k", "--worker-class", "--host", "-h", "--hostname",
    "-t", "--timeout", "-c", "--config", "--chdir", "--app-dir", "--log-level", "--threads", "--env-file",
    "--reload-dir", "--server.port", "--server.address", "--prefix", "--cwd", "-C", "--dir", "--name", "-e",
    "--with", "--python", "--exec", "--watch", "--project", "--directory", "--worker-tmp-dir", "--settings",
    "--access-logfile", "--error-logfile", "--log-file", "--env", "-r", "--require", "--loader", "--import",
    "--keep-alive", "--server.headless", "-A", "--app",
}


def split_segments(line):
    """Splits a shell line on && ; || and |, outside quotes."""
    segs, cur, quote, i = [], "", "", 0
    while i < len(line):
        c = line[i]
        if quote:
            if c == quote:
                quote = ""
            cur += c
        elif c in "\"'":
            quote = c
            cur += c
        elif c in ";|&":
            if c == "&" and i + 1 < len(line) and line[i + 1] == ">":
                cur += c
            else:
                segs.append(cur)
                cur = ""
        else:
            cur += c
        i += 1
    segs.append(cur)
    return [s.strip() for s in segs if s.strip()]


def tokens(seg):
    # Windows paths: shlex would eat their backslashes.
    seg = re.sub(r"([A-Za-z0-9_.])\\(?=[A-Za-z0-9_.])", r"\1/", seg)
    try:
        return shlex.split(seg, comments=True)
    except ValueError:
        return seg.split()


def norm(cwd, rel):
    """rel resolved from cwd; None when it leaves the repository."""
    rel = rel.replace("\\", "/")
    path = posixpath.normpath(posixpath.join(cwd or ".", rel))
    if path.startswith("..") or path.startswith("/"):
        return None
    return path


class Canon(dict):
    """launcher, entry (repo-relative), kind, mode, plus port details."""


def canonical(line, cwd, repo, strict=True, _depth=0):
    """The last launch command on line, or None.

    When the last one's target isn't in the repo, an earlier command on the
    line is only a step before it, so the answer is None. repo needs .set (file paths), .scripts(dir), .package(dir). With strict, a
    command whose target isn't in the repo is rejected.
    """
    result = None
    for seg in split_segments(line):
        toks = tokens(seg)
        if len(toks) == 2 and toks[0] == "cd":
            moved = norm(cwd, toks[1])
            cwd = moved if moved is not None else cwd
            continue
        c = _segment(toks, cwd, repo, strict, _depth)
        if c is not None:
            result = c
        elif strict and _segment(toks, cwd, repo, False, _depth) is not None:
            result = None
    return result


def _segment(toks, cwd, repo, strict, depth):
    if depth > 4:
        return None
    env = {}
    while toks:
        t = toks[0]
        if _ASSIGN.match(t):
            k, _, v = t.partition("=")
            env[k] = v
            toks = toks[1:]
        elif t in _WRAPPERS:
            toks = toks[1:]
        elif t in ("export", "set"):
            return None
        elif t in _RUNNERS and len(toks) > 2 and toks[1] == "run":
            toks = toks[2:]
            while toks and toks[0].startswith("-"):
                toks = toks[2:] if toks[0] in _VALUE_FLAGS else toks[1:]
            if toks and toks[0].endswith(".py"):
                toks = ["python"] + toks  # uv and others run scripts directly
        elif t in ("sh", "bash", "/bin/sh", "/bin/bash") and len(toks) > 2 and toks[1] in ("-c", "-lc"):
            return canonical(toks[2], cwd, repo, strict, depth + 1)
        else:
            break
    if not toks:
        return None
    exe, args = posixpath.basename(toks[0].replace("\\", "/")), toks[1:]
    if exe.endswith(".exe"):
        exe = exe[:-4]
    c = None
    if _PYTHON.match(exe):
        c = _python(args, cwd, repo, env)
    elif exe in ("streamlit", "gradio", "uvicorn", "hypercorn", "gunicorn", "waitress-serve", "flask", "fastapi"):
        c = _pytool(exe, args, cwd, repo, env)
    elif exe == "django-admin" and "runserver" in args:
        c = Canon(launcher="django", entry=norm(cwd, "manage.py"), kind="python", mode="")
    elif exe == "manage.py" and "runserver" in args:
        c = _python(["manage.py"] + args, cwd, repo, env)
    elif exe in ("node", "nodemon", "tsx", "ts-node", "ts-node-dev", "bun", "deno"):
        c = _node(exe, args, cwd, repo, strict, depth)
    elif exe in ("npm", "yarn", "pnpm"):
        c = _npm(exe, args, cwd, repo, strict, depth)
    elif exe in ("next", "vite", "react-scripts", "electron"):
        c = _jstool(exe, args, cwd)
    elif exe in ("serve", "http-server", "live-server"):
        c = Canon(launcher="static-server", entry=norm(cwd, _first(args) or "."), kind="static", mode="")
    if c is None or c.get("entry") is None:
        return None
    if strict and not exists(c, repo):
        return None
    c.setdefault("port", _port(args, env, c["launcher"]))
    return c


def exists(c, repo):
    """Whether the command's target is in the repo."""
    entry = c["entry"]
    if c["launcher"] == "static-server":
        return True
    return entry in repo.set


def _first(args):
    """The first positional argument, skipping flags and their values."""
    i = 0
    while i < len(args):
        a = args[i]
        if a == "--":
            i += 1
            continue
        if a.startswith("-"):
            i += 2 if a in _VALUE_FLAGS else 1
            continue
        return a
    return None


def _value(args, *names):
    for i, a in enumerate(args):
        for n in names:
            if a == n and i + 1 < len(args):
                return args[i + 1]
            if n.startswith("--") and a.startswith(n + "="):
                return a[len(n) + 1:]
    return None


def module_path(mod, cwd, repo, run=False):
    """The file a dotted module names, or its most likely path if missing.

    run is for "python -m", which starts a package's __main__.
    """
    base = norm(cwd, mod.replace(".", "/"))
    if base is None:
        return None
    for cand in (base + ".py", base + ("/__main__.py" if run else "/__init__.py")):
        if cand in repo.set:
            return cand
    return base + ".py"


def _python(args, cwd, repo, env):
    i = 0
    while i < len(args):
        a = args[i]
        if a == "-m" and i + 1 < len(args):
            mod, rest = args[i + 1], args[i + 2:]
            if mod == "http.server":
                return Canon(launcher="static-server", entry=norm(cwd, "."), kind="static", mode="")
            if mod in ("uvicorn", "streamlit", "flask", "gunicorn", "hypercorn", "gradio", "waitress", "fastapi"):
                return _pytool("waitress-serve" if mod == "waitress" else mod, rest, cwd, repo, env)
            if mod in ("pip", "venv", "pytest", "unittest", "virtualenv", "pre_commit", "black", "build", "ensurepip"):
                return None
            return Canon(launcher="python", entry=module_path(mod, cwd, repo, run=True), kind="python", mode="")
        if a == "-c":
            return None
        if a.startswith("-"):
            i += 1
            continue
        if not a.endswith(".py"):
            return None
        path = norm(cwd, a)
        if posixpath.basename(a) == "manage.py":
            if "runserver" not in args:
                return None
            return Canon(launcher="django", entry=path, kind="python", mode="")
        if posixpath.basename(a) in ("setup.py", "get-pip.py"):
            return None
        return Canon(launcher="python", entry=path, kind="python", mode="")
    return None


def _pytool(exe, args, cwd, repo, env):
    if exe == "streamlit":
        if not args or args[0] != "run":
            return None
        target = _first(args[1:])
        return target and Canon(launcher="streamlit", entry=norm(cwd, target), kind="python", mode="")
    if exe == "gradio":
        target = _first(args)
        if not target or not target.endswith(".py"):
            return None
        return Canon(launcher="gradio", entry=norm(cwd, target), kind="python", mode="")
    if exe == "fastapi":
        if not args or args[0] not in ("run", "dev"):
            return None
        target = _first(args[1:])
        if not target:
            target = next((f for f in ("main.py", "app.py", "api.py", "app/main.py", "app/app.py", "app/api.py")
                           if norm(cwd, f) in repo.set), "main.py")
        return Canon(launcher="asgi", entry=norm(cwd, target), kind="python", mode="")
    if exe == "flask":
        if "run" not in args:
            return None
        app = _value(args, "--app", "-A") or env.get("FLASK_APP")
        if app:
            app = app.split(":")[0]
            entry = norm(cwd, app) if app.endswith(".py") else module_path(app, cwd, repo)
        else:
            entry = next((norm(cwd, f) for f in ("wsgi.py", "app.py") if norm(cwd, f) in repo.set), norm(cwd, "app.py"))
        return Canon(launcher="flask", entry=entry, kind="python", mode="")
    # uvicorn, hypercorn, gunicorn, waitress-serve
    chdir = _value(args, "--chdir", "--app-dir")
    if chdir:
        cwd = norm(cwd, chdir) or cwd
    target = _first(args)
    if not target:
        return None
    mod = re.split(r"[:(]", target)[0]
    if mod.endswith(".py"):
        mod = mod[:-3]
    if not re.match(r"^[A-Za-z_][\w.]*$", mod):
        return None
    if re.search(r"(^|\.)(wsgi|asgi)$", mod) and norm(cwd, "manage.py") in repo.set:
        return Canon(launcher="django", entry=norm(cwd, "manage.py"), kind="python", mode="")
    worker = _value(args, "-k", "--worker-class") or ""
    asgi = exe in ("uvicorn", "hypercorn") or "uvicorn" in worker
    return Canon(launcher="asgi" if asgi else "gunicorn", entry=module_path(mod, cwd, repo), kind="python", mode="")


def node_file(rel, cwd, repo):
    """Node's own resolution of a script argument."""
    path = norm(cwd, rel)
    if path is None:
        return None
    if rel in (".", "./"):
        main = repo.package(path).get("main")
        return node_file(main, path, repo) if isinstance(main, str) and main not in (".", "./") else norm(path, "index.js")
    for cand in (path, path + ".js", path + ".mjs", path + ".ts", path + "/index.js", path + "/index.ts"):
        if cand in repo.set:
            return cand
    return path


def _node(exe, args, cwd, repo, strict, depth):
    if exe == "bun":
        if args and args[0] in ("run", "start", "dev"):
            rest = args[1:] if args[0] == "run" else args
            target = _first(rest)
            if target and re.search(r"\.[cm]?[jt]sx?$", target):
                return Canon(launcher="node", entry=node_file(target, cwd, repo), kind="node", mode="")
            return _npm("npm", ["run"] + rest, cwd, repo, strict, depth)
        return None
    if exe == "deno":
        return None
    if exe == "tsx" and args and args[0] == "watch":
        args = args[1:]
    if "-e" in args or "-v" in args or "--version" in args or "--test" in args:
        if exe == "node":
            return None
    target = _first(args)
    if target is None:
        if exe != "nodemon":
            return None
        target = "."
    if not re.match(r"^[\w./\\@-]+$", target):
        return None
    entry = node_file(target, cwd, repo)
    return Canon(launcher="node", entry=entry, kind="node", mode="")


def _npm(exe, args, cwd, repo, strict, depth):
    folder = _value(args, "--prefix", "--cwd", "-C", "--dir")
    if folder:
        cwd = norm(cwd, folder) or cwd
    words, i = [], 0
    while i < len(args):
        if args[i] == "--":
            break
        if args[i].startswith("-"):
            i += 2 if args[i] in ("--prefix", "--cwd", "-C", "--dir", "-w", "--workspace", "-F", "--filter") else 1
            continue
        words.append(args[i])
        i += 1
    if words and words[0] in ("run", "run-script"):
        words = words[1:]
    elif exe == "npm" and words and words[0] not in ("start",):
        return None
    elif words and words[0] in ("exec", "dlx"):
        return _segment(words[1:], cwd, repo, strict, depth + 1)
    if not words or not _LAUNCH_SCRIPT.match(words[0]):
        # yarn and pnpm run binaries directly: "pnpm next dev".
        if exe != "npm" and words and words[0] in ("next", "vite", "react-scripts", "nodemon"):
            return _segment(words, cwd, repo, strict, depth + 1)
        return None
    name = words[0]
    body = repo.scripts(cwd).get(name)
    if body is None and strict:
        return None
    if body is not None:
        inner = canonical(body, cwd, repo, True, depth + 1)
        if inner is not None and len(re.findall(r"concurrently|npm-run-all|run-p", body)) == 0:
            inner["via"] = name
            return inner
    return Canon(launcher="npm", entry=norm(cwd, "package.json"), kind="node", mode=script_mode(name), via=name)


def script_mode(name):
    """dev for watch-style scripts, prod for those serving a build."""
    return "dev" if re.search(r"(^|[:\-_])(dev|develop)($|[:\-_])", name) else "prod"


def _jstool(exe, args, cwd):
    sub = args[0] if args and not args[0].startswith("-") else ""
    entry = norm(cwd, "package.json")
    if exe == "next":
        if sub not in ("", "dev", "start"):
            return None
        return Canon(launcher="next", entry=entry, kind="node", mode="prod" if sub == "start" else "dev")
    if exe == "vite":
        if sub not in ("", "dev", "serve", "preview"):
            return None
        return Canon(launcher="vite", entry=entry, kind="node", mode="prod" if sub == "preview" else "dev")
    if exe == "react-scripts":
        return Canon(launcher="cra", entry=entry, kind="node", mode="dev") if sub == "start" else None
    return Canon(launcher="electron", entry=entry, kind="node", mode="")


def _port(args, env, launcher):
    """The port and host a command sets, if any."""
    out = {"number": None, "var": None, "host": None}
    raw = _value(args, "--port", "--server.port", "-p")
    bind = _value(args, "--bind", "-b")
    if launcher == "django":
        for a in args:
            if re.match(r"^([\w.\[\]]+:)?(\d{2,5}|\$\{?\w+.*)$", a):
                bind = a if ":" in a or not a.startswith("$") else ":" + a
                if a.isdigit():
                    bind = ":" + a
    if bind:
        m = re.match(r"^([^:$]*):(.+)$", bind)
        if m:
            out["host"] = m.group(1) or None
            raw = raw or m.group(2)
    raw = raw or env.get("PORT")
    if raw:
        m = re.match(r"^\$\{?([A-Za-z_]\w*)(?::?-(\d+))?\}?$", raw)
        if m:
            out["var"], raw = m.group(1), m.group(2) or ""
        if raw.isdigit() and 0 < int(raw) < 65536:
            out["number"] = int(raw)
    out["host"] = _value(args, "--host", "--server.address", "--hostname") or out["host"]
    if out["host"] and not re.match(r"^[\w.:\[\]-]{1,60}$", out["host"]):
        out["host"] = None
    return out

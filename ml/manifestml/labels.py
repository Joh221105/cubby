"""Weak labels from files that say how a repository is run.

Sources, most trusted first: Dockerfile, Procfile, README front matter (Hugging
Face Spaces), README commands, GitHub Pages, version files, package.json.

Every label belongs to one group, taken from its primary source:
  direct  the source spells out what it starts ("uvicorn app.main:app")
  script  the source says "npm start", and package.json scripts, which the
          rule-based baseline also reads, say what that means
  leaky   package.json is the only source
Only direct labels are independent of what the baseline reads.
"""
import re

from . import commands, tree as T

PRIORITY = ["dockerfile", "procfile", "readme_frontmatter", "readme", "pages", "version_file", "package_json"]
LEAKY = {"package_json"}

_DOCKERFILE = re.compile(r"(^|/)(dockerfile(\.[\w-]+)?|[\w-]+\.dockerfile)$", re.I)
_PROCFILE = re.compile(r"^procfile$", re.I)
_README = re.compile(r"^readme(\.(md|markdown|rst|txt))?$", re.I)


def is_dockerfile(path):
    return bool(_DOCKERFILE.search(path)) and T.depth(path) <= 2


def readme_path(t):
    names = [f for f in t.files if _README.match(f)]
    return sorted(names, key=lambda f: (not f.lower().endswith(".md"), f))[0] if names else None


# --- Libraries ---

def library(t):
    """Whether this is a package others install, going by its own README.

    Such a README's commands are about the reader's project, not this one.
    """
    path = readme_path(t)
    text = t.text(path, 200_000) if path else ""
    names = set()
    for f, pattern in (("pyproject.toml", r"(?m)^name\s*=\s*[\"']([\w.-]+)"), ("setup.cfg", r"(?m)^name\s*=\s*([\w.-]+)"),
                       ("setup.py", r"\bname\s*=\s*[\"']([\w.-]+)")):
        names.update(re.findall(pattern, t.text(f))[:1])
    for name in names:
        loose = re.sub(r"[-_.]+", "[-_.]", re.escape(name).replace("\\-", "-").replace("\\.", "."))
        if re.search(r"(pip3? install|uv add|poetry add|uv pip install)\s+(?:-U\s+|--upgrade\s+)?[\"'`]?%s\b(?!/)" % loose, text, re.I):
            return True
    for folder in T.package_dirs(t):
        pkg = t.package(folder)
        name = pkg.get("name")
        if isinstance(name, str) and name and not pkg.get("private"):
            if re.search(r"(npm (?:i|install|add)|yarn add|pnpm (?:add|i|install)|bun add)\s+(?:-\S+\s+)*%s(?![\w/-])" % re.escape(name), text):
                return True
    return False


# --- Dockerfile ---------------------------------------------------------------

def docker_lines(text):
    """Logical instructions: comments dropped, continuations joined."""
    out, cur = [], ""
    for line in text.splitlines():
        s = line.strip()
        if s.startswith("#") or (not s and not cur):
            continue
        if s.endswith("\\") or s.endswith("`"):
            cur += s[:-1] + " "
            continue
        out.append((cur + s).strip())
        cur = ""
    if cur:
        out.append(cur.strip())
    return out


def parse_exec(value):
    """A CMD/ENTRYPOINT value as one shell line."""
    value = value.strip()
    if value.startswith("["):
        parts = re.findall(r'"((?:[^"\\]|\\.)*)"', value)
        parts = [p.replace('\\"', '"') for p in parts]
        if len(parts) >= 3 and parts[0].rsplit("/", 1)[-1] in ("sh", "bash") and parts[1] in ("-c", "-lc"):
            return parts[2]
        return " ".join("'%s'" % p if re.search(r"[\s;&|]", p) else p for p in parts)
    return value


def parse_dockerfile(text):
    d = {"stages": [], "cmd": None, "entrypoint": None, "expose": [], "env": {}, "copy": []}
    args = {}
    sub = lambda s: re.sub(r"\$\{?(\w+)(?::-([^}]*))?\}?", lambda m: args.get(m.group(1), m.group(2) or ""), s)
    for line in docker_lines(text):
        op, _, rest = line.partition(" ")
        op, rest = op.upper(), rest.strip()
        if op == "ARG":
            k, _, v = rest.partition("=")
            args.setdefault(k.strip(), v.strip().strip('"'))
        elif op == "FROM":
            words = [w for w in rest.split() if not w.startswith("--")]
            if words:
                names = {s["name"]: s["image"] for s in d["stages"] if s["name"]}
                image = sub(words[0])
                name = words[2].lower() if len(words) >= 3 and words[1].lower() == "as" else ""
                d["stages"].append({"image": names.get(image.lower(), image), "name": name})
                d.update(cmd=None, entrypoint=None, expose=[], copy=[])
        elif op == "CMD":
            d["cmd"] = parse_exec(rest)
        elif op == "ENTRYPOINT":
            d["entrypoint"] = parse_exec(rest)
        elif op == "EXPOSE":
            for w in rest.split():
                m = re.match(r"^(\d{2,5})(/tcp)?$", sub(w) or "")
                if m:
                    d["expose"].append(int(m.group(1)))
        elif op == "ENV":
            m = re.match(r"^(\w+)\s+([^=]+)$", rest)
            pairs = [(m.group(1), m.group(2))] if m else re.findall(r'(\w+)=("[^"]*"|\S+)', rest)
            for k, v in pairs:
                d["env"][k] = args[k] = v.strip().strip('"')
        elif op in ("COPY", "ADD") and "--from" not in rest:
            words = [w for w in rest.split() if not w.startswith("--")]
            d["copy"] += [w.strip("/").replace("./", "", 1) for w in words[:-1]]
    return d


def image_runtime(image):
    """(kind, version) a base image provides, such as ("python", "3.11")."""
    name, _, tag = image.lower().partition("@")[0].partition(":")
    base = name.rsplit("/", 1)[-1]
    m = re.match(r"^v?(\d+)(?:\.(\d+))?", tag)
    if base == "python":
        ver = "%s.%s" % m.groups() if m and m.group(2) and m.group(1) == "3" else None
        return "python", ver
    if base == "node":
        return "node", m.group(1) if m else None
    if base == "uv":
        m = re.search(r"python(3\.\d+)", tag)
        return "python", m.group(1) if m else None
    if base in ("bun",):
        return "node", None
    return None, None


def shell_script(line, cwds, t):
    """The repo script a command runs, when that's all it does."""
    toks = commands.tokens(line)
    if toks and toks[0] in ("sh", "bash", "/bin/sh", "/bin/bash"):
        toks = toks[1:]
    if toks and toks[0].endswith(".sh"):
        for cwd in cwds:
            p = commands.norm(cwd, toks[0].lstrip("/"))
            if p in t.set:
                return p
            p = commands.norm(cwd, T.basename(toks[0]))
            if p in t.set:
                return p
    return None


def resolve(line, cwds, t, withheld):
    for cwd in cwds:
        c = commands.canonical(line, cwd, t)
        if c:
            return c, line, cwd
    script = shell_script(line, cwds, t)
    if script:
        withheld.append(script)
        for cwd in cwds:
            found = None
            for raw in t.text(script, 20000).splitlines():
                c = commands.canonical(raw, cwd, t)
                if c:
                    found = (c, raw.strip(), cwd)
            if found:
                return found
    return None


def from_dockerfiles(t, out):
    paths = sorted((f for f in t.files if is_dockerfile(f)),
                   key=lambda f: (T.depth(f), T.basename(f).lower() != "dockerfile", f))
    for path in paths:
        out["withheld"].append(path)
        d = parse_dockerfile(t.text(path, 40000))
        if not d["stages"]:
            continue
        final = image_runtime(d["stages"][-1]["image"])
        builders = [image_runtime(s["image"]) for s in d["stages"]]
        kind, version = final if final[0] else next((b for b in builders if b[0]), (None, None))
        folder = T.dirname(path)
        cwds = [folder, "."] + [c for c in d["copy"] if c and t.is_dir(c)]
        cwds += [T.join(folder, c) for c in d["copy"] if c and t.is_dir(T.join(folder, c))]
        lines = []
        if d["entrypoint"] and d["cmd"]:
            lines = [d["entrypoint"] + " " + d["cmd"], d["cmd"], d["entrypoint"]]
        else:
            lines = [x for x in (d["cmd"], d["entrypoint"]) if x]
        hit = None
        for line in lines:
            hit = resolve(line, list(dict.fromkeys(cwds)), t, out["withheld"])
            if hit:
                break
        nginx = any(x in d["stages"][-1]["image"].lower() for x in ("nginx", "httpd", "caddy"))
        if nginx:
            d["expose"] = []  # the web server's port, not the app's
        out["docker"].append({"path": path, "kind": kind, "version": version, "expose": d["expose"],
                              "env": d["env"], "hit": hit, "nginx": nginx})


# --- README -------------------------------------------------------------------

_FENCE = re.compile(r"^\s*(```+|~~~+)\s*([\w+-]*)")
_SHELL_LANGS = {"", "bash", "sh", "shell", "console", "zsh", "cmd", "powershell", "bat", "text", "plaintext", "shellsession", "terminal", "ps1", "bashrc", "batch", "txt"}
_PROMPT = re.compile(r"^\s*(?:\([\w.-]+\)\s*)?(?:[$%>❯]|PS [^>]*>|C:\\[^>]*>)\s+")


def readme_commands(text):
    """(line, inline) for each shell-looking line, in order of appearance."""
    out, fence, lang = [], None, ""
    for line in text.splitlines()[:3000]:
        m = _FENCE.match(line)
        if m:
            if fence is None:
                fence, lang = m.group(1)[:3], m.group(2).lower()
            elif m.group(1).startswith(fence) and not m.group(2):
                fence = None
            continue
        if fence is not None:
            if lang in _SHELL_LANGS and len(line) < 300:
                out.append((_PROMPT.sub("", line).strip(), False))
        elif re.match(r"^(    |\t)\S", line) and len(line) < 300:
            out.append((_PROMPT.sub("", line).strip(), False))
        else:
            for code in re.findall(r"`([^`\n]{4,200})`", line):
                if " " in code:
                    out.append((_PROMPT.sub("", code).strip(), True))
    return out


# Scripts a README runs once, rather than to start the app.
_UTILITY = re.compile(r"(^|[/_-])(init|seed|train|tests?|runtests|build|generate|create|migrate|setup|make|extract|fetch|ingest|download|"
                      r"convert|scrape|eval|evaluate|benchmarks?|preprocess|prepare|populate|import|export|check|verify|validate|"
                      r"install|update|upload|clean|demo_data|tools|scripts|predict|inference)([_./-]|$)", re.I)
# Databases and caches, not the app's own port.
_SERVICE_PORTS = {27017, 6379, 5432, 3306, 9200, 11434, 5672, 9092}
_LOCALHOST = re.compile(r"(?:localhost|127\.0\.0\.1|0\.0\.0\.0):(\d{2,5})")
_OPEN_HTML = re.compile(r"(?:open|double[- ]?click|launch|run|load|visit|view)[^.\n]{0,60}?([\w./-]*index\.html)", re.I)
_LIVE_SERVER = re.compile(r"live[- ]server", re.I)


def from_readme(t, out):
    path = readme_path(t)
    if not path:
        return
    out["withheld"].append(path)
    text = t.text(path, 200_000)
    front = re.match(r"^\ufeff?---\s*\n(.*?)\n---\s*(\n|$)", text, re.S)
    if front:
        meta = dict(re.findall(r"^(\w+):\s*['\"]?([^'\"\n#]+?)['\"]?\s*$", front.group(1), re.M))
        if meta.get("sdk") in ("gradio", "streamlit"):
            sdk, app = meta["sdk"], meta.get("app_file", "app.py")
            line = ("streamlit run " if sdk == "streamlit" else "python ") + app
            c = commands.canonical(line, ".", t)
            out["front"] = {"hit": (c, line, ".") if c else None, "sdk": sdk}
            m = re.match(r"^(3\.\d+)", meta.get("python_version", ""))
            out["front"]["version"] = m.group(1) if m else None
    cwd, visited = ".", []
    for line, inline in readme_commands(text):
        start = cwd
        if not inline:
            # A cd lasts past its line, as it would in the reader's terminal.
            for seg in commands.split_segments(line):
                toks = commands.tokens(seg)
                if len(toks) != 2 or toks[0] != "cd":
                    continue
                for cand in (commands.norm(cwd, toks[1]), commands.norm(".", toks[1])):
                    if cand is not None and t.is_dir(cand):
                        cwd = cand
                        visited.append(cwd)
                        break
                else:
                    cwd = "."
        for base in dict.fromkeys([start, "."] + visited[::-1]):
            c = commands.canonical(line, base, t)
            hit = (c, line, base) if c else None
            if not hit and not inline and re.match(r"^(bash |sh )?\./?[\w/-]+\.sh\b", line):
                hit = resolve(line, [base], t, out["withheld"])
            if hit:
                out["readme"].append(hit)
                break
        else:
            # Remember commands that look right but whose target is missing.
            if commands.canonical(line, cwd, t, strict=False):
                out["readme_missing"] += 1
    ports = [int(p) for p in _LOCALHOST.findall(text)]
    out["readme_ports"] = list(dict.fromkeys(p for p in ports if 80 <= p < 65536 and p not in _SERVICE_PORTS))
    m = re.search(r"(?:^|[\s`])(?:export |set )?([A-Z_]*PORT)\s*=\s*\d{4,5}", text)
    out["readme_port_env"] = m.group(1) if m else None
    opens = [m.lstrip("./") for m in _OPEN_HTML.findall(text)]
    out["readme_html"] = next((p for p in opens if p in t.set), None)
    out["readme_live"] = bool(_LIVE_SERVER.search(text))


# --- Labels -------------------------------------------------------------------

def command_key(c):
    return "%s %s %s" % (c["launcher"], c["entry"], c["mode"])


def label(t, has_pages=False):
    out = {"withheld": [], "docker": [], "readme": [], "readme_missing": 0, "readme_ports": [], "front": None,
           "readme_port_env": None, "readme_html": None, "readme_live": False, "procfile": None}
    from_dockerfiles(t, out)
    is_library = library(t)
    from_readme(t, out)
    if is_library:
        out.update(readme=[], readme_missing=0, readme_ports=[], readme_port_env=None)
    for f in t.files:
        if _PROCFILE.match(f):
            out["withheld"].append(f)
            m = re.search(r"^web:\s*(.+)$", t.text(f, 10000), re.M)
            if m:
                out["procfile"] = resolve(m.group(1).strip(), ["."], t, out["withheld"])

    hits = []  # (source, canon, raw, cwd, web evidence)
    for d in out["docker"]:
        if d["hit"]:
            hits.append(("dockerfile",) + tuple(d["hit"]) + (bool(d["expose"]),))
    if out["procfile"]:
        hits.append(("procfile",) + tuple(out["procfile"]) + (True,))
    if out["front"] and out["front"]["hit"]:
        hits.append(("readme_frontmatter",) + tuple(out["front"]["hit"]) + (True,))
    # One-off scripts aren't launch commands. A server started directly comes
    # before a plain script, which stays as another acceptable answer.
    runs = [h for h in out["readme"] if h[0]["launcher"] != "python" or not _UTILITY.search(h[0]["entry"])]
    runs = [h for h in runs if h[0]["launcher"] != "node" or not h[0]["entry"].startswith("scripts/")]
    runs.sort(key=lambda h: h[0]["launcher"] == "python")
    for h in runs:
        hits.append(("readme",) + tuple(h) + (bool(out["readme_ports"]),))
    scripts = t.scripts(".")
    for name in ("start", "dev"):
        if name in scripts:
            c = commands.canonical("npm run " + name, ".", t)
            if c:
                hits.append(("package_json", c, "npm run " + name, ".", False))

    static_tree = not any(T.basename(f) == "package.json" for f in t.files) and not any(f.endswith(".py") for f in t.files)
    if not static_tree:  # a file server next to app code isn't the app
        hits = [h for h in hits if h[1]["launcher"] != "static-server"]
    labels = {}

    def put(field, entries):
        """entries: (source, value, whether package scripts were needed)."""
        entries = [e for e in entries if e[1] is not None]
        entries.sort(key=lambda e: PRIORITY.index(e[0]))  # stable: keeps order within a source
        own = [e for e in entries if e[0] not in LEAKY] or entries
        if not own:
            return
        values = list(dict.fromkeys(e[1] for e in own))
        group = "leaky" if own[0][0] in LEAKY else "script" if own[0][2] else "direct"
        labels[field] = {
            "value": own[0][1], "source": own[0][0], "acceptable": values,
            "sources": sorted({e[0] for e in entries}), "conflict": len(values) > 1, "group": group,
        }

    put("command", [(s, command_key(c), "via" in c) for s, c, _, _, _ in hits])
    put("entrypoint", [(s, c["entry"], "via" in c) for s, c, _, _, _ in hits if c["launcher"] != "static-server"])
    put("launcher", [(s, c["launcher"], "via" in c) for s, c, _, _, _ in hits])

    kinds = [(s, c["kind"], "via" in c) for s, c, _, _, _ in hits]
    kinds += [("dockerfile", d["kind"], False) for d in out["docker"] if d["kind"] and not d["hit"]]
    if static_tree:
        if any(d["nginx"] for d in out["docker"]):
            kinds.append(("dockerfile", "static", False))
        if out["readme_html"] or out["readme_live"]:
            kinds.append(("readme", "static", False))
        if has_pages:
            kinds.append(("pages", "static", False))
    put("runtime_kind", kinds)

    types = []
    for s, c, _, _, web in hits:
        if c["launcher"] == "electron":
            types.append((s, "window", "via" in c))
        elif c["launcher"] == "static-server":
            types.append((s, "static-site", False))
        elif c["launcher"] in commands.WEB or web or c["port"]["number"] or c["port"]["var"]:
            types.append((s, "web-server", "via" in c))
    types += [(s, "static-site", False) for s, k, _ in kinds if k == "static"]
    put("launch_type", types)

    kind = labels.get("runtime_kind", {}).get("value")
    versions = []
    for d in out["docker"]:
        if d["version"] and d["kind"] == kind:
            versions.append(("dockerfile", "%s %s" % (d["kind"], d["version"]), False))
    if out["front"] and out["front"]["version"]:
        versions.append(("readme_frontmatter", "python " + out["front"]["version"], False))
    for name, k, pat in ((".python-version", "python", r"^(?:cpython-)?(3\.\d+)"), ("runtime.txt", "python", r"^python-(3\.\d+)"),
                         (".nvmrc", "node", r"^v?(\d+)"), (".node-version", "node", r"^v?(\d+)"),
                         (".tool-versions", "python", r"(?m)^python\s+(3\.\d+)"), (".tool-versions", "node", r"(?m)^nodejs\s+(\d+)")):
        if name in t.set:
            out["withheld"].append(name)
            m = re.search(pat, t.text(name, 2000).strip())
            if m and (kind is None or k == kind):
                versions.append(("version_file", "%s %s" % (k, m.group(1)), False))
    engines = t.package(".").get("engines")
    if isinstance(engines, dict) and kind in (None, "node"):
        m = re.search(r"\d+", str(engines.get("node", "")))
        if m:
            versions.append(("package_json", "node " + m.group(0), False))
    put("runtime_version", versions)

    # How the app takes its port: the launcher's own flag, or a variable some
    # source sets. Acceptable answers come from the primary command only.
    if hits and labels.get("launch_type", {}).get("value") == "web-server":
        s, c = hits_primary(hits)
        modes = list(commands.PORT_MODES.get(c["launcher"], []))
        if c["port"]["var"]:
            modes = modes or ["env:" + c["port"]["var"]]
        if c["launcher"] in ("node", "npm", "python"):
            names = [k for d in out["docker"] for k in d["env"] if k == "PORT" or k.endswith("_PORT")]
            names = [n for n in names if n in ("PORT", "APP_PORT", "SERVER_PORT", "GRADIO_SERVER_PORT", "FLASK_PORT")]
            if out["readme_port_env"] in ("PORT", "APP_PORT", "SERVER_PORT", "GRADIO_SERVER_PORT", "FLASK_PORT"):
                names.append(out["readme_port_env"])
            modes += ["env:" + n for n in dict.fromkeys(names)]
        if modes:
            labels["port_handling"] = {"value": modes[0], "source": s, "acceptable": list(dict.fromkeys(modes)),
                                       "sources": [s], "conflict": False, "group": labels["command"]["group"]}
    # Only the canonical form is kept: raw lines are other people's text and
    # can hold keys.
    commands_seen = [{"source": s, "cwd": cwd, "canonical": command_key(c)} for s, c, _, cwd, _ in hits]
    return {
        "labels": labels, "commands": commands_seen, "withheld": sorted(set(out["withheld"])),
        "multi_service": multi_service(hits, t), "library": is_library, "readme_missing_targets": out["readme_missing"],
    }


_STARTS_SERVER = re.compile(r"\b(uvicorn\.run|app\.run|\w+\.launch|serve_forever|run_server)\(")


def multi_service(hits, t):
    """Whether the sources start more than one server, such as an API and a UI."""
    parts = set()
    for s, c, _, _, _ in hits:
        if s in LEAKY:
            continue
        entry = c["entry"]
        if c["launcher"] == "static-server":
            continue
        if c["kind"] == "node":
            folder = T.dirname(entry)
            while folder != "." and T.join(folder, "package.json") not in t.set:
                folder = T.dirname(folder)
            parts.add(("package", folder))
        elif T.basename(entry) in ("wsgi.py", "asgi.py"):
            continue  # another way into the same server
        elif c["launcher"] in commands.WEB or _STARTS_SERVER.search(t.text(entry)):
            parts.add(("python", entry))
    return len(parts) > 1


def hits_primary(hits):
    ordered = sorted((h for h in hits if h[0] not in LEAKY), key=lambda h: PRIORITY.index(h[0])) or hits
    return ordered[0][0], ordered[0][1]

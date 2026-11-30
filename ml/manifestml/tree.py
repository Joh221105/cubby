"""Static reading of one extracted repository."""
import json
import os
import re

from . import extract


class Tree:
    def __init__(self, root):
        self.root = root
        self.files = extract.list_files(root)
        self.set = set(self.files)
        self._text = {}

    def text(self, rel, limit=400_000):
        if rel not in self._text:
            if rel not in self.set:
                return ""
            with open(os.path.join(self.root, rel), "rb") as f:
                self._text[rel] = f.read(limit).decode("utf-8", "replace")
        return self._text[rel]

    def json(self, rel):
        try:
            value = json.loads(self.text(rel).lstrip("\ufeff"))
        except (ValueError, RecursionError):
            return {}
        return value if isinstance(value, dict) else {}

    def package(self, folder="."):
        return self.json(join(folder, "package.json"))

    def scripts(self, folder="."):
        s = self.package(folder).get("scripts")
        if not isinstance(s, dict):
            return {}
        return {str(k): v for k, v in s.items() if isinstance(v, str)}

    def is_dir(self, rel):
        return rel in (".", "") or any(f.startswith(rel + "/") for f in self.files)


def join(folder, rel):
    return rel if folder in (".", "") else folder + "/" + rel


def depth(rel):
    return rel.count("/")


def dirname(rel):
    return rel.rpartition("/")[0] or "."


def basename(rel):
    return rel.rpartition("/")[2]


_SKIP_PY = re.compile(r"(^|/)(tests?|docs?|examples?|migrations|\.github)(/|$)|(^|/)(test_|conftest|setup\.py)")
PY_FRAMEWORKS = ("streamlit", "gradio", "django", "fastapi", "flask")
JS_FRAMEWORKS = (("next", "next"), ("express", "express"), ("vite", "vite"))


def py_imports(text):
    """Top-level modules a Python file imports (by text, never by importing)."""
    found = set()
    for m in re.finditer(r"^[ \t]*(?:from|import)[ \t]+([A-Za-z_]\w*)", text, re.M):
        found.add(m.group(1).lower())
    return found


def app_python_files(tree, max_depth=4):
    return [f for f in tree.files if f.endswith(".py") and depth(f) <= max_depth and not _SKIP_PY.search(f)]


def dependencies(tree, folder="."):
    pkg = tree.package(folder)
    names = set()
    for key in ("dependencies", "devDependencies"):
        if isinstance(pkg.get(key), dict):
            names.update(pkg[key])
    return names


def package_dirs(tree, max_depth=2):
    return [dirname(f) for f in tree.files if basename(f) == "package.json" and depth(f) <= max_depth]


def frameworks(tree):
    """Every sampled framework whose use is visible in source or dependencies."""
    found = set()
    for f in app_python_files(tree):
        found |= py_imports(tree.text(f)) & set(PY_FRAMEWORKS)
    for folder in package_dirs(tree):
        deps = dependencies(tree, folder)
        for dep, name in JS_FRAMEWORKS:
            if dep in deps:
                found.add(name)
    if not found and not package_dirs(tree) and not app_python_files(tree):
        if any(basename(f).lower() == "index.html" and depth(f) <= 1 for f in tree.files):
            found.add("static")
    return found


# Most specific first: the stratum a multi-framework repo is counted in.
PRIORITY = PY_FRAMEWORKS + ("next", "express", "vite", "static")


def stratum(tree):
    found = frameworks(tree)
    for name in PRIORITY:
        if name in found:
            return name
    return None

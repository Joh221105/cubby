"""How far fixed rules get on Python entry files, on train and dev only.

Each rule is told which framework the repo uses, which its imports show. The
rules read the withheld view. They were written while looking at train and dev,
so these are in-sample numbers about the entry file alone, not the command.
"""
import os

PY = ("streamlit", "gradio", "fastapi", "flask", "django")
NAME_RANK = ["app", "main", "streamlit_app", "server", "run", "wsgi", "asgi", "home", "demo", "webui", "index", "api"]


def _pool(stratum, feats):
    cands = [c for c in feats["candidates"] if c["lang"] == "python"]
    if stratum == "django":
        return [c for c in cands if c["path"].rpartition("/")[2] == "manage.py"]
    return [c for c in cands if stratum in c["imports"]]


def shallowest(stratum, feats):
    """One line: the shallowest file that imports the framework."""
    pool = _pool(stratum, feats)
    return min(pool, key=lambda c: (c["depth"], c["path"]))["path"] if pool else None


def ranked(stratum, feats):
    """Creates the app or starts a server, then depth, then a usual name."""
    def key(c):
        starts = c["app_object"] if stratum in ("fastapi", "flask") else c["runs_server"] or c["set_page_config"] or c["main_guard"]
        return (not starts, "pages" in c["path"].split("/")[:-1], c["depth"],
                NAME_RANK.index(c["name"]) if c["name"] in NAME_RANK else len(NAME_RANK), c["path"])
    pool = _pool(stratum, feats)
    return min(pool, key=key)["path"] if pool else None


def report(rows, feats, folder):
    lines = ["# Python entry files: fixed rules, train and dev", "",
             "In-sample, entry file only, direct labels, framework given. \"Listed\" is how often the label is a Python file the scan lists at all.", "",
             "| Split | Framework | Labeled | Shallowest importing file | Ranking rule | Listed |", "|---|---|---:|---:|---:|---:|"]
    for split in ("train", "dev"):
        totals = [0, 0, 0, 0]
        for stratum in PY:
            c = [0, 0, 0, 0]
            for r in rows:
                lab = r["labels"].get("entrypoint")
                if r["stratum"] != stratum or r["split"] != split or lab is None or lab["group"] != "direct":
                    continue
                f = feats[r["repo"]]
                want = lab["value"]
                c[0] += 1
                c[1] += shallowest(stratum, f) == want
                c[2] += ranked(stratum, f) == want
                c[3] += want in [x["path"] for x in f["candidates"]]
            totals = [a + b for a, b in zip(totals, c)]
            lines.append("| %s | %s | %d | %d | %d | %d |" % (split, stratum, *c))
        lines.append("| **%s** | **all** | %d | %d | %d | %d |" % (split, *totals))
    with open(os.path.join(folder, "headroom_train_dev.md"), "w") as f:
        f.write("\n".join(lines) + "\n")
    print("\n".join(lines))

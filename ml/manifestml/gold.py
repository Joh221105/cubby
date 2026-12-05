"""Compares weak labels with one model's quick answers for a sample of repos."""
import collections
import csv
import json
import os
import re

from . import labels, tree as T

FIELDS = ["runtime_kind", "runtime_version", "launch_type", "entrypoint", "launcher", "port_handling"]


def packets(cache, rows, repo_dir, folder):
    """Prints what a reviewer needs for each gold repo, without its labels."""
    with open(os.path.join(folder, "gold.jsonl"), encoding="utf-8") as f:
        wanted = {json.loads(line)["repo"] for line in f}
    for r in [r for r in rows if r["repo"] in wanted]:
        t = T.Tree(repo_dir(cache, r["repo"]))
        print("\n##### %s (%s) pages=%s" % (r["repo"], r["stratum"], r["has_pages"]))
        files = [f for f in t.files if T.depth(f) <= 2 and not re.search(r"\.(png|jpe?g|svg|gif|ico|webp|csv|woff2?|ttf|mp[34])$", f)]
        print("FILES", " ".join(files[:45]), "..." if len(files) > 45 else "")
        for f in t.files:
            if (labels.is_dockerfile(f) or f.lower() in ("procfile", ".python-version", "runtime.txt", ".nvmrc")) and T.depth(f) <= 2:
                keep = [x for x in labels.docker_lines(t.text(f)) if re.match(r"^(FROM|CMD|ENTRYPOINT|EXPOSE|WORKDIR|ENV \w*PORT|web|python|3|v?\d)", x)]
                print("[%s]" % f, " | ".join(keep)[:400])
        for d in T.package_dirs(t)[:3]:
            s = {k: v[:70] for k, v in t.scripts(d).items() if re.match(r"start|dev|serve|preview|build", k)}
            print("[%s/package.json]" % d, json.dumps(s), t.package(d).get("engines", ""))
        rp = labels.readme_path(t)
        if rp:
            lines = [x for x in t.text(rp).splitlines()
                     if re.search(r"run |start|serve|localhost|python |npm|yarn|pnpm|docker|uvicorn|flask|index\.html|PORT|^cd |node |Python 3|sdk|app_file", x)]
            print("[README]", "\n   ".join(x.strip()[:130] for x in lines[:16]))
        shown = 0
        for f in T.app_python_files(t):
            m = re.findall(r"(?m)^.*(?:uvicorn\.run\(|\.launch\(|app\.run\(|= ?FastAPI\(|= ?Flask\(|set_page_config).*$", t.text(f))
            if m and shown < 5:
                shown += 1
                print("  {%s}" % f, " // ".join(x.strip()[:90] for x in m[:3]))
        for f in t.files:
            if re.search(r"\.(js|ts|mjs)$", f) and T.depth(f) <= 2 and shown < 6 and not re.search(r"dist/|public/|\.min\.", f):
                m = re.findall(r"(?m)^.*(?:\.listen\(|process\.env\.PORT).*$", t.text(f))
                if m:
                    shown += 1
                    print("  {%s}" % f, " // ".join(x.strip()[:90] for x in m[:2]))


def agreement(rows, folder):
    """Compares weak labels with the model-reviewed answers in gold.jsonl."""
    by_repo = {r["repo"]: r for r in rows}
    with open(os.path.join(folder, "gold.jsonl"), encoding="utf-8") as f:
        answers = [json.loads(line) for line in f]
    tally = collections.defaultdict(collections.Counter)
    by_split = collections.defaultdict(collections.Counter)
    sheet = []
    for g in answers:
        r = by_repo[g["repo"]]
        for field in FIELDS:
            want, lab = g["answers"].get(field), r["labels"].get(field)
            if lab is not None and lab["group"] == "leaky":
                lab, kind = None, "leaky"
            else:
                kind = "independent"
            got = lab["value"] if lab else None
            accept = want if isinstance(want, list) else [want]
            if kind == "leaky":
                verdict = "label leaky"
            elif not g["is_app"]:
                verdict = "not an app" if lab else "both blank"
            elif lab is None and want is None:
                verdict = "both blank"
            elif lab is None:
                verdict = "label missing"
            elif want is None:
                verdict = "reviewer unsure"
            elif got in accept or (field == "port_handling" and set(lab["acceptable"]) & set(accept)):
                verdict = "agree"
            else:
                verdict = "disagree"
            tally[field][verdict] += 1
            by_split[r["split"]][verdict] += 1
            sheet.append({"repo": g["repo"], "url": r["url"] + "/tree/" + r["sha"], "stratum": r["stratum"], "split": r["split"],
                          "is_app": g["is_app"], "field": field, "weak_label": got or "",
                          "source": lab["source"] if lab else "", "group": lab["group"] if lab else "", "conflict": lab["conflict"] if lab else "",
                          "model_reviewed": " or ".join(a for a in accept if a) if want else "", "verdict": verdict,
                          "note": g.get("note", ""), "human_verdict": "", "human_value": ""})
    with open(os.path.join(folder, "review.csv"), "w", newline="", encoding="utf-8") as f:
        w = csv.DictWriter(f, list(sheet[0]), lineterminator="\n")
        w.writeheader()
        w.writerows(sheet)
    out = {}
    for field in FIELDS:
        c = tally[field]
        judged = c["agree"] + c["disagree"]
        out[field] = dict(sorted(c.items()), judged=judged, agreement=round(c["agree"] / judged, 4) if judged else None)
    res = {"reviewed": len(answers), "status": "model-reviewed, not human-verified",
           "not_an_app": sum(not g["is_app"] for g in answers), "fields": out,
           "labels_version": "v2, after labeler changes made with these answers known",
           "repos_by_split": collections.Counter(by_repo[g["repo"]]["split"] for g in answers),
           "agree_by_split": {s: {"agree": c["agree"], "judged": c["agree"] + c["disagree"]} for s, c in sorted(by_split.items())}}
    with open(os.path.join(folder, "agreement.json"), "w", encoding="utf-8") as f:
        json.dump(res, f, indent=1, sort_keys=True)
        f.write("\n")
    print(json.dumps(res, indent=1, sort_keys=True))

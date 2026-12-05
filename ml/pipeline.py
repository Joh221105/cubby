"""Command line for the dataset pipeline. Run as: python3 -I ml/pipeline.py <step>

Steps that need the network: search, sample, fetch. The rest read the cache.
"""
import argparse
import collections
import json
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)  # -I leaves the script's folder off the path

from manifestml import extract, features, github, gold, headroom, labels, sample, splits, tree, views  # noqa: E402

DATA = os.path.join(HERE, "data")


def read_jsonl(name):
    with open(os.path.join(DATA, name), encoding="utf-8") as f:
        return [json.loads(line) for line in f]


def write_jsonl(name, rows):
    with open(os.path.join(DATA, name), "w", encoding="utf-8") as f:
        for r in rows:
            f.write(json.dumps(r, sort_keys=True) + "\n")


def write_json(path, value):
    with open(path, "w", encoding="utf-8") as f:
        json.dump(value, f, indent=1, sort_keys=True)
        f.write("\n")


def fetch(cache):
    """Downloads every pinned repo again, checking each tree's hash."""
    bad = 0
    for r in read_jsonl("repos.jsonl"):
        root = sample.repo_dir(cache, r["repo"])
        if not os.path.isdir(root):
            try:
                sample.fetch_one(cache, r["repo"], r["sha"])
            except (github.FetchError, extract.ExtractError) as e:
                print("%s: %s" % (r["repo"], e))
                bad += 1
                continue
        if not os.path.isdir(root) or extract.tree_hash(root) != r["tree_sha256"]:
            print("%s: files differ from the dataset" % r["repo"])
            bad += 1
    print("%d problems" % bad)


def split(cache):
    rows = read_jsonl("repos.jsonl")
    prints = {r["repo"]: splits.fingerprint(tree.Tree(sample.repo_dir(cache, r["repo"]))) for r in rows}
    dups = splits.near_duplicates(prints)
    dropped = {b for _, b, _ in dups}
    kept = [r for r in rows if r["repo"] not in dropped]
    write_json(os.path.join(DATA, "splits.json"), {
        "seed": splits.SEED, "threshold": splits.DUP_THRESHOLD, "assignment": splits.assign(kept),
        "near_duplicates": [{"kept": a, "dropped": b, "score": s} for a, b, s in dups]})
    print("%d kept, %d near-duplicates" % (len(kept), len(dups)))


def label(cache):
    with open(os.path.join(DATA, "splits.json")) as f:
        assignment = json.load(f)["assignment"]
    out = []
    for r in read_jsonl("repos.jsonl"):
        if r["repo"] not in assignment:
            continue
        root = sample.repo_dir(cache, r["repo"])
        t = tree.Tree(root)
        lab = labels.label(t, r["has_pages"])
        row = {k: r[k] for k in ("repo", "url", "sha", "license", "stratum", "query_stratum", "stars_bucket", "has_pages", "tree_sha256")}
        row.update(lab, split=assignment[r["repo"]])
        out.append(row)
        blind = sample.repo_dir(cache, r["repo"], "withheld")
        views.build(root, blind, lab["withheld"])
        bad = views.forbidden(blind)
        if bad:
            raise SystemExit("%s: label sources left in the withheld view: %s" % (r["repo"], bad))
    write_jsonl("examples.jsonl", out)
    print(json.dumps(stats(out), indent=1))


def leak_rate(cache):
    """How often a withheld view still says how its label is launched."""
    counts, examples = collections.Counter(), collections.Counter()
    for r in read_jsonl("examples.jsonl"):
        lab = r["labels"].get("entrypoint")
        if r["split"] == "test" or lab is None or lab["group"] == "leaky":
            continue
        hits = views.leaks(tree.Tree(sample.repo_dir(cache, r["repo"], "withheld")), lab["value"])
        counts[lab["group"], "labeled"] += 1
        counts[lab["group"], "in a source file"] += any(src for _, src in hits)
        counts[lab["group"], "in any other file"] += any(not src for _, src in hits)
        for f, src in hits:
            if not src:
                examples[tree.basename(f)] += 1
    out = {"splits": "train, dev", "counts": {" / ".join(k): v for k, v in sorted(counts.items())},
           "non_source_files": examples.most_common(15)}
    write_json(os.path.join(HERE, "reports", "withheld_leaks.json"), out)
    print(json.dumps(out, indent=1))


def stats(rows):
    counts = collections.Counter((r["stratum"], r["split"]) for r in rows)
    out = {"repos": len(rows), "by_stratum_split": {"%s/%s" % k: v for k, v in sorted(counts.items())},
           "by_split": collections.Counter(r["split"] for r in rows), "multi_service": sum(r["multi_service"] for r in rows), "library": sum(r["library"] for r in rows),
           "direct_command_by_stratum": {k: sum(r["stratum"] == k and r["labels"].get("command", {}).get("group") == "direct" for r in rows) for k in sorted({r["stratum"] for r in rows})},
           "any_command_by_stratum": {k: sum(r["stratum"] == k and "command" in r["labels"] and r["labels"]["command"]["group"] != "leaky" for r in rows) for k in sorted({r["stratum"] for r in rows})},
           "missing_readme_targets": sum(r["readme_missing_targets"] > 0 for r in rows), "fields": {}}
    for field in sorted({f for r in rows for f in r["labels"]}):
        ls = [r["labels"][field] for r in rows if field in r["labels"]]
        out["fields"][field] = {
            "labeled": len(ls), "group": dict(sorted(collections.Counter(l["group"] for l in ls).items())),
            "conflict": sum(l["conflict"] for l in ls), "source": dict(sorted(collections.Counter(l["source"] for l in ls).items()))}
    return out


# The frozen test split of each dataset version. v1's scores had been seen when
# v2 was cut; see ml/README.md.
VERSIONS = {"v1": "b09f1bf4857dcd85da37cd220e44d6eb69e5e893bd1c3921e027531c00653389"}


def freeze(check):
    rows = [r for r in read_jsonl("examples.jsonl") if r["split"] == "test"]
    path = os.path.join(DATA, "test_manifest.json")
    now = splits.frozen(rows)
    if check or os.path.exists(path):
        with open(path) as f:
            if json.load(f)["sha256"] != now["sha256"]:
                raise SystemExit("the test split changed since it was frozen")
        print("test split unchanged: %d examples, %s" % (len(rows), now["sha256"]))
        return
    write_json(path, dict(now, version="v2", previous=VERSIONS))
    print("froze %d examples: %s" % (len(rows), now["sha256"]))


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("step", choices=["search", "sample", "topup", "fetch", "split", "label", "stats", "freeze", "check", "packets", "agreement", "headroom", "leaks"])
    ap.add_argument("--cache", default="")
    ap.add_argument("--target", type=int, default=60)
    ap.add_argument("--max-mb", type=int, default=950)
    a = ap.parse_args()
    if a.cache:
        os.makedirs(a.cache, mode=0o700, exist_ok=True)
    if a.step == "search":
        sample.search_all(a.cache, os.path.join(DATA, "search_log.json"))
    elif a.step == "sample":
        sample.sample(a.cache, a.target, a.max_mb * 1_000_000, os.path.join(DATA, "repos.jsonl"),
                      os.path.join(DATA, "sample_log.json"))
    elif a.step == "topup":
        sample.top_up(a.cache, a.target, a.max_mb * 1_000_000, os.path.join(DATA, "repos.jsonl"),
                      os.path.join(DATA, "sample_log.json"))
    elif a.step == "fetch":
        fetch(a.cache)
    elif a.step == "split":
        split(a.cache)
    elif a.step == "label":
        label(a.cache)
    elif a.step == "stats":
        s = stats(read_jsonl("examples.jsonl"))
        write_json(os.path.join(HERE, "reports", "dataset.json"), s)
        print(json.dumps(s, indent=1))
    elif a.step in ("freeze", "check"):
        freeze(a.step == "check")
    elif a.step == "packets":
        gold.packets(a.cache, read_jsonl("examples.jsonl"), sample.repo_dir, os.path.join(HERE, "gold"))
    elif a.step == "agreement":
        gold.agreement(read_jsonl("examples.jsonl"), os.path.join(HERE, "gold"))
    elif a.step == "leaks":
        leak_rate(a.cache)
    elif a.step == "headroom":
        rows = [r for r in read_jsonl("examples.jsonl") if r["split"] != "test"]
        feats = {r["repo"]: features.features(tree.Tree(sample.repo_dir(a.cache, r["repo"], "withheld"))) for r in rows}
        headroom.report(rows, feats, os.path.join(HERE, "reports"))


if __name__ == "__main__":
    main()

"""Stratified sampling of public repositories."""
import collections
import datetime
import json
import os
import random
import re

from . import extract, github, spam, tree

SEED = 20261130
STRATA = {
    "streamlit": ["topic:streamlit", "streamlit app in:name,description"],
    "gradio": ["topic:gradio", "gradio app in:name,description"],
    "flask": ["topic:flask", "flask web app in:name,description"],
    "fastapi": ["topic:fastapi", "fastapi app in:name,description"],
    "django": ["topic:django", "django app in:name,description"],
    "vite": ["topic:vite", "vite react app in:name,description"],
    "next": ["topic:nextjs", "nextjs app in:name,description"],
    "express": ["topic:expressjs", "express server app in:name,description"],
    "static": ["topic:html-css-javascript language:HTML", "game language:HTML in:name,description"],
}
STARS = ["0..2", "3..30", "31..100000"]
MAX_REPO_KB = 6000
MAX_TARBALL = 6 << 20
# Lists, courses, and component libraries aren't launchable apps.
_NOT_APP = re.compile(r"awesome|tutorial|course|cheat-?sheet|interview|roadmap|\.github\.io$|component|plugin|boilerplate-collection", re.I)


def search_all(cache, log_path):
    """Runs every query once, saving candidates to the cache and a query log."""
    out, log = [], []
    for name, queries in STRATA.items():
        for q in queries:
            for stars in STARS:
                full = "%s stars:%s size:20..%d archived:false fork:false" % (q, stars, MAX_REPO_KB)
                full = full.replace(" fork:false", "")  # forks are excluded by default
                items, total = github.search(full, 1)
                now = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
                log.append({"query": full, "stratum": name, "total": total, "returned": len(items), "at": now})
                print("%-10s %-70s %6d %4d" % (name, full[:70], total, len(items)), flush=True)
                for it in items:
                    if it.get("fork") or it.get("archived") or it.get("is_template"):
                        continue
                    lic = it.get("license") or {}
                    out.append({
                        "repo": it["full_name"], "query_stratum": name, "stars_bucket": stars,
                        "license": lic.get("spdx_id") or "NONE",
                        "has_pages": bool(it.get("has_pages")),
                    })
    with open(os.path.join(cache, "candidates.jsonl"), "w") as f:
        for row in out:
            f.write(json.dumps(row, sort_keys=True) + "\n")
    with open(log_path, "w") as f:
        json.dump(log, f, indent=1, sort_keys=True)
        f.write("\n")


def order(rows, seed=SEED):
    """Shuffled per stratum, round-robin across star buckets, one per owner."""
    out = {}
    for name in STRATA:
        buckets = collections.OrderedDict((s, []) for s in STARS)
        for r in sorted(rows, key=lambda r: (r["repo"].lower(), r["stars_bucket"])):
            if r["query_stratum"] == name and not _NOT_APP.search(r["repo"].split("/")[1]):
                buckets[r["stars_bucket"]].append(r)
        rng = random.Random("%d/%s" % (seed, name))
        for b in buckets.values():
            rng.shuffle(b)
        queue = []
        while any(buckets.values()):
            for b in buckets.values():
                if b:
                    queue.append(b.pop())
        out[name] = queue
    return out


def repo_id(full_name):
    return full_name.lower().replace("/", "__")


def repo_dir(cache, full_name, view="asis"):
    """Views end in the repo's own name, since Detect reads the folder's name."""
    return os.path.join(cache, "repos", repo_id(full_name), view, full_name.split("/")[1])


_NAME = re.compile(r"^[A-Za-z0-9-]+/[A-Za-z0-9._-]+$")


def fetch_one(cache, full_name, ref):
    """Downloads and unpacks one repo. Returns (sha, counts, bytes)."""
    if not _NAME.match(full_name) or full_name.split("/")[1] in (".", ".."):
        raise extract.ExtractError("odd name")
    data, n = github.download_tarball(full_name, ref, MAX_TARBALL)
    if data is None:
        return None, "too big", n
    sha = extract.commit_sha(data)
    dest = repo_dir(cache, full_name)
    os.makedirs(os.path.dirname(dest), mode=0o700)
    counts = extract.extract(data, dest)
    return sha, counts, n


def keep_or_reason(cache, full_name):
    """(stratum, None) for a repo to keep, or (None, why not)."""
    t = tree.Tree(repo_dir(cache, full_name))
    rule = spam.matched(t)
    if rule:
        return None, "spam: " + rule
    found = tree.stratum(t)
    return (found, None) if found else (None, "no sampled framework")


def top_up(cache, target, max_bytes, rows_path, log_path):
    """Drops spam from the sample, then refills strata from the same queues.

    Each queue resumes after the candidates already tried, so a replacement is
    the next one the sampler would have reached. Removed repos aren't recorded,
    only counted per rule.
    """
    with open(rows_path) as f:
        old = [json.loads(line) for line in f]
    with open(os.path.join(cache, "candidates.jsonl")) as f:
        queues = order([json.loads(line) for line in f])
    removed, rejects, kept = collections.Counter(), collections.Counter(), []
    tried = collections.Counter()
    for r in old:
        rule = spam.matched(tree.Tree(repo_dir(cache, r["repo"])))
        if rule:
            removed[rule] += 1
        else:
            kept.append(r)
    have = collections.Counter(r["stratum"] for r in kept)
    owners = {r["repo"].split("/")[0].lower() for r in kept}
    tried_before = {r["repo"].lower() for r in old}
    downloaded, added = 0, collections.Counter()
    for name, queue in queues.items():
        for c in queue:
            if have[name] >= target or downloaded >= max_bytes:
                break
            owner = c["repo"].split("/")[0].lower()
            if c["repo"].lower() in tried_before or owner in owners or os.path.isdir(os.path.dirname(os.path.dirname(repo_dir(cache, c["repo"])))):
                continue
            tried_before.add(c["repo"].lower())
            tried[name] += 1
            try:
                sha, counts, n = fetch_one(cache, c["repo"], "HEAD")
            except (github.FetchError, extract.ExtractError, FileExistsError) as e:
                rejects[str(e) or type(e).__name__] += 1
                continue
            downloaded += n
            found, why = (None, counts) if sha is None else keep_or_reason(cache, c["repo"])
            if why is None and have[found] >= target:
                why = "stratum full"
            if why:
                rejects[why] += 1
                continue
            have[found] += 1
            added[found] += 1
            owners.add(owner)
            kept.append(dict(c, sha=sha, url="https://github.com/" + c["repo"], stratum=found, added="v2",
                             tree_sha256=extract.tree_hash(repo_dir(cache, c["repo"])), extract=counts, tarball_bytes=n))
    kept.sort(key=lambda r: r["repo"].lower())
    with open(rows_path, "w") as f:
        for r in kept:
            f.write(json.dumps(r, sort_keys=True) + "\n")
    with open(log_path) as f:
        log = json.load(f)
    log["v2"] = {"removed_as_spam": removed, "tried": tried, "rejected": rejects, "added": added,
                 "bytes_downloaded": downloaded, "kept": collections.Counter(r["stratum"] for r in kept)}
    with open(log_path, "w") as f:
        json.dump(log, f, indent=1, sort_keys=True)
        f.write("\n")
    print(json.dumps(log["v2"], indent=1))


def sample(cache, target, max_bytes, out_path, log_path):
    with open(os.path.join(cache, "candidates.jsonl")) as f:
        rows = [json.loads(line) for line in f]
    queues, accepted, owners, seen = order(rows), collections.Counter(), set(), set()
    downloaded, kept = 0, []
    rejects = collections.Counter()
    attempts = collections.Counter()
    while True:
        progressed = False
        for name, queue in queues.items():
            if accepted[name] >= target or attempts[name] > target * 4:
                continue
            while queue:
                c = queue.pop(0)
                owner = c["repo"].split("/")[0].lower()
                if c["repo"].lower() not in seen and owner not in owners:
                    break
            else:
                continue
            progressed = True
            seen.add(c["repo"].lower())
            attempts[name] += 1
            if downloaded >= max_bytes:
                break
            try:
                sha, counts, n = fetch_one(cache, c["repo"], "HEAD")
            except (github.FetchError, extract.ExtractError, FileExistsError) as e:
                rejects[str(e) or type(e).__name__] += 1
                continue
            downloaded += n
            if sha is None:
                rejects[counts] += 1
                continue
            found, why = keep_or_reason(cache, c["repo"])
            if why:
                rejects[why] += 1
                continue
            if accepted[found] >= target:
                rejects["stratum full"] += 1
                continue
            accepted[found] += 1
            owners.add(owner)
            kept.append(dict(c, sha=sha, url="https://github.com/" + c["repo"], stratum=found,
                             tree_sha256=extract.tree_hash(repo_dir(cache, c["repo"])), extract=counts, tarball_bytes=n))
            if len(kept) % 20 == 0:
                print(len(kept), dict(accepted), "%.0f MB" % (downloaded / 1e6), flush=True)
        if not progressed or downloaded >= max_bytes:
            break
    kept.sort(key=lambda r: r["repo"].lower())
    with open(out_path, "w") as f:
        for r in kept:
            f.write(json.dumps(r, sort_keys=True) + "\n")
    with open(log_path, "w") as f:
        json.dump({"accepted": accepted, "attempts": attempts, "rejected": rejects,
                   "bytes_downloaded": downloaded, "seed": SEED, "target_per_stratum": target,
                   "unique_candidates": len({r["repo"].lower() for r in rows})}, f, indent=1, sort_keys=True)
        f.write("\n")
    print(dict(accepted), dict(rejects), downloaded)

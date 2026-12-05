"""Near-duplicate removal, owner-disjoint splits, and the frozen test hash."""
import hashlib
import json
import random
import re

from . import tree as T

SEED = 20261130
DUP_THRESHOLD = 0.5
_SOURCE = re.compile(r"\.(py|js|jsx|ts|tsx|html|css|vue|svelte)$")
_GENERATED = re.compile(r"(^|/)(dist|build|vendor|migrations|lib)/|\.min\.|\.d\.ts$")


def fingerprint(t):
    """Hashes of a repo's non-trivial source lines."""
    out = set()
    for f in t.files:
        if _SOURCE.search(f) and not _GENERATED.search(f):
            for line in t.text(f).splitlines():
                s = " ".join(line.split())
                if 15 <= len(s) <= 300:
                    out.add(int.from_bytes(hashlib.blake2b(s.encode("utf-8", "replace"), digest_size=8).digest(), "big"))
    return out


def near_duplicates(prints):
    """(kept name, dropped name, score) for pairs too alike to keep both."""
    counts = {}
    for p in prints.values():
        for h in p:
            counts[h] = counts.get(h, 0) + 1
    limit = max(4, len(prints) // 20)  # lines this common are boilerplate
    sets = {n: {h for h in p if counts[h] <= limit} for n, p in prints.items()}
    shared, index = {}, {}
    for n in sorted(sets):
        for h in sets[n]:
            for other in index.get(h, ()):
                shared[(other, n)] = shared.get((other, n), 0) + 1
            index.setdefault(h, []).append(n)
    dropped, out = set(), []
    for (a, b), inter in sorted(shared.items()):
        small = min(len(sets[a]), len(sets[b]))
        union = len(sets[a]) + len(sets[b]) - inter
        # Containment catches a small template copied into a bigger repo.
        score = max(inter / union, inter / small if small >= 30 and inter / union >= 0.2 else 0)
        if score >= DUP_THRESHOLD and a not in dropped and b not in dropped:
            dropped.add(b)
            out.append((a, b, round(score, 3)))
    return out


def assign(rows, seed=SEED, dev=0.2, test=0.2):
    """repo -> split, by owner, balanced within each stratum."""
    owners = {}
    for r in rows:
        owners.setdefault(r["repo"].split("/")[0].lower(), []).append(r)
    groups = {}
    for owner, rs in owners.items():
        groups.setdefault(min(r["stratum"] for r in rs), []).append(owner)
    out = {}
    for name in sorted(groups):
        names = sorted(groups[name])
        random.Random("%d/split/%s" % (seed, name)).shuffle(names)
        n_test, n_dev = round(len(names) * test), round(len(names) * dev)
        for i, owner in enumerate(names):
            split = "test" if i < n_test else "dev" if i < n_test + n_dev else "train"
            for r in owners[owner]:
                out[r["repo"]] = split
    return out


def frozen(rows):
    """A hash per test example, and one over them all."""
    items = {}
    for r in sorted(rows, key=lambda r: r["repo"]):
        body = json.dumps({k: r[k] for k in ("repo", "sha", "tree_sha256", "stratum", "labels")}, sort_keys=True)
        items[r["repo"]] = hashlib.sha256(body.encode()).hexdigest()
    total = hashlib.sha256("".join("%s %s\n" % kv for kv in sorted(items.items())).encode()).hexdigest()
    return {"examples": items, "sha256": total}

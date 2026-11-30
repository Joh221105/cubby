# Manifest inference: dataset and baseline

`cubby init` drafts a manifest with hand-written rules (`internal/scaffold`). This folder measures how good those rules are on public projects, to decide what to do about them. **There is no model here, and the result is that there shouldn't be one yet.**

Files are only read. Nothing here runs, installs, imports, or builds a downloaded project. Whether an app actually starts was not measured.

## What's here

| Path | What it is |
|---|---|
| `pipeline.py`, `manifestml/` | sampler, defensive extractor, spam rules, weak labeler, splits (standard library only) |
| `data/repos.jsonl` | 540 sampled repos: URL, commit, license id, hash of the extracted files |
| `data/examples.jsonl` | 534 after near-duplicate removal: labels with their sources, groups, and conflicts; split |
| `data/splits.json`, `data/test_manifest.json` | splits by owner; hashes of the test split |
| `data/search_log.json`, `data/sample_log.json` | queries with their times, and rejection counts |
| `gold/` | 52 repos answered by a model, **not human-verified**; see [`gold/REVIEW.md`](gold/REVIEW.md) |
| `reports/` | results |
| `../cmd/cubby-eval/` | runs the real detector and scores it |

Only URLs, commits, license ids, paths, and derived values are committed. 237 of the 540 repos declare no license, so their files must not be redistributed. Treat everything the dataset links to as untrusted, and don't run it.

## Running it

```sh
cache=/somewhere/outside/this/repo
python3 -I ml/pipeline.py fetch --cache $cache       # pinned commits, about 500 MB
python3 -I ml/pipeline.py label --cache $cache       # labels and withheld views
python3 -I ml/pipeline.py check                      # the test split is unchanged
go run ./cmd/cubby-eval -cache $cache -split test -out ml/reports/baseline_test
go run ./cmd/cubby-eval -cache $cache -split train,dev -errors -out ml/reports/baseline_train_dev
python3 -I ml/pipeline.py headroom --cache $cache    # entry-file rules, train and dev
python3 -I ml/pipeline.py leaks --cache $cache       # what the withheld view still gives away
for t in ml/tests/test_*.py; do python3 -I $t; done
```

The harness refuses to run if any file differs from the dataset, and refuses to list individual errors on the test split. `search` and `sample` can't be repeated, since GitHub's results move. A repo its owner deletes is lost.

## Versions

- **v1** (test hash `b09f1bf4…`) had a template-spam cluster in its static stratum: 24 of 60 repos. Its test results were seen before v2 was cut. The detector was not changed between versions, so nothing was tuned to them, but v2's test split is not untouched.
- **v2** (test hash `8ef11eb5…`) removes spam and lures by content rules applied to every framework (`manifestml/spam.py`): a GitHub workflow that writes randomly worded commits to a stamp file (24 removed), and READMEs whose title or first lines offer cheats, cracks, or account generators (1 removed). The rules ran over all 540 repos; only static ones matched. The static stratum was refilled by continuing the same seeded queue: 68 tried, 20 of them spam, 13 with no sampled framework, 10 a stratum already full, 25 kept. The splits were recut by the same procedure, which moved only static repos. The test split was frozen once, before v2 was scored. Only counts are kept for removed repos. A rule can miss other spam.
- The branch that made v1 printed one earlier v1 test hash, before labeler changes. It was never committed, so that step can't be audited.

## How labels were made

Commands come from Dockerfiles, then Procfiles, then Hugging Face front matter, then READMEs, then package.json. They are reduced to launcher, entry file, and dev or prod, so equivalent commands compare equal. Each field's label keeps its source, all acceptable values, and whether sources conflicted. Labels fall in three groups by how independent they are of what the detector reads:

| Group | Meaning | command | entrypoint | runtime_version |
|---|---|---:|---:|---:|
| direct | the source spells out what it starts | 202 | 195 | 153 |
| script | the source says `npm start`, and package.json, which the detector also reads, says what that is | 112 | 112 | 0 |
| leaky | package.json is the only source | 32 | 32 | 19 |

**Only direct labels are headlined.** They are almost all Python: direct command labels per framework are fastapi 47, flask 39, streamlit 37, gradio 35, django 20, express 11, static 9, next 3, vite 1. Nothing here says how good the detector is on Node apps; their labels are mostly script-mediated.

`runtime_kind`, `launch_type`, `launcher`, and `port_handling` mostly follow from the framework, which is how repos were sampled. A lookup table of framework to most common value beats the detector on them, so they are shown as diagnostics beside that lookup. Documented port and host were dropped: the detector never predicts them. Static repos aren't scored, because their labels nearly repeat the detector's own check.

Repos whose README tells readers to install them as a package lose README labels, since those commands are about the reader's project. This also drops a few real apps that are published as packages. 46 repos are marked `library`. 50 are marked `multi_service`: the sources start more than one server, so one command isn't the whole answer. Both are included in the scores unless unlabeled.

The **withheld view** drops run files, CI and deploy config, editor and dev-container folders, shell and batch scripts, task files, text docs, all Markdown but the README's title, package scripts and engines, and any script a label was read through. It is not leak-free. Among 151 direct entry-file labels on train and dev, 6 views still name the launch line in a non-source file and 48 in a source file (a comment, a docstring, `uvicorn.run("main:app")`). Source files can't be withheld from something that reads source. See `reports/withheld_leaks.json`.

## Limits of the sample

- GitHub search, first page only, `sort=updated`: at most the 100 newest per query out of up to 240,000. Push times weren't recorded. Re-running two of the larger queries later the same day returned repos pushed over about the previous six hours. Recently pushed repos are unlike the average project.
- Equal quotas per framework, at most one repo per owner. Overall numbers describe this mix, not GitHub, and not the projects Cubby's user has.
- Command labels exist for 314 of 534 repos (59%) outside package.json, unevenly by framework, and only for documented projects. Where none is labeled the detector does worse: its launch target exists in 25% of those repos against 54% of labeled ones on train and dev. So accuracy here is probably flattering.
- Near-duplicate removal (shared lines, 0.5) over-drops and under-drops: containment caught some unrelated pairs, and it did not catch the v1 spam template, whose pages share little text.

## What the numbers say

Full tables: [`reports/baseline_test.md`](reports/baseline_test.md), [`reports/baseline_train_dev.md`](reports/baseline_train_dev.md). Intervals are 95% Wilson. Cells under 20 repos show only their size.

Direct labels, strict:

| | Detector | Framework lookup |
|---|---|---|
| Entry file, test | 14/44, 31.8% [20.0, 46.6] | 17/44, 38.6% [25.7, 53.4] |
| Entry file, dev only | 16/45, 35.6% [23.2, 50.2] | 15/45, 33.3% [21.4, 47.9] |
| Entry file, train + dev | 42/149, 28.2% [21.6, 35.9] | 59/149, 39.6% [32.1, 47.6] (in-sample) |
| Command, test | 10/44, 22.7% [12.8, 37.0] | 15/44, 34.1% [21.9, 48.9] |

The lookup is fitted on train and is told the framework; the detector has to work it out. Even so, the detector is not shown to beat guessing the usual file for the framework. On test the difference is 3 of 44 and within noise, and on dev they tie.

Entry files, `reports/headroom_train_dev.md`: in-sample, entry file only, with the framework given, on the withheld view. The detector, which has to work out the framework, is right on 39 of 139 Python repos.

| Rule | Train | Dev |
|---|---:|---:|
| the shallowest file importing the framework | 69/99 | 28/40 |
| a ranking rule (creates the app, depth, name) | 77/99 | 30/40 |
| label is a file the scan lists | 99/99 | 40/40 |

The one-line rule gets most of the way; the fancier rule is worth 10 more repos of 139, on data it was written against. Labels are noisy at that scale, and no test was run.

## Recommendation

Rules first, no model now. Read Dockerfiles, Procfiles, and READMEs when they're there, add Django and Gradio rules, look in subfolders, use the framework a file imports to choose the entry, and stop drafting `MyApp`. Then measure again. Whether anything is left for a model can't be told from this data: the labels are noisy, the labeled repos are the documented ones, and the test split is small.

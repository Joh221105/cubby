# Manifest inference: dataset and baseline

`cubby init` drafts a manifest with hand-written rules (`internal/scaffold`). This folder measures how good those rules are on public projects, and what changing them did. **There is no model here, and the result is that there shouldn't be one yet.**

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
| `reports/baseline_*`, `headroom_*` | the detector before the rules below, with the files labels come from in view |
| `reports/rules_*`, `detector_*` | each rule's worth, and the detector now |
| `reports/runfile_rules_dropped.md` | rules that were tried and taken out |
| `../cmd/cubby-eval/` | runs the real detector and scores it |

Only URLs, commits, license ids, paths, and derived values are committed. 237 of the 540 repos declare no license, so their files must not be redistributed. Treat everything the dataset links to as untrusted, and don't run it.

## Running it

```sh
cache=/somewhere/outside/this/repo
python3 -I ml/pipeline.py fetch --cache $cache       # pinned commits, about 500 MB
python3 -I ml/pipeline.py label --cache $cache       # labels and withheld views
python3 -I ml/pipeline.py check                      # the test split is unchanged
go run ./cmd/cubby-eval -cache $cache -split dev -ablation -cross -out ml/reports/rules_dev
go run ./cmd/cubby-eval -cache $cache -split dev -errors -out ml/reports/detector_dev     # -rules none: before
go run ./cmd/cubby-eval -cache $cache -split test -compare -out ml/reports/rules_test     # once, after review
python3 -I ml/pipeline.py headroom --cache $cache    # entry-file rules, train and dev
python3 -I ml/pipeline.py leaks --cache $cache       # what the withheld view still gives away
for t in ml/tests/test_*.py; do python3 -I $t; done
```

The harness refuses to run if any file differs from the dataset, and on the test split refuses to list individual errors or to take rules apart. The `baseline_*` reports are from commit `d1c6c49`, whose harness scored direct labels on the full view. It doesn't any more: a detector that may read run files would be reading the answers. `search` and `sample` can't be repeated, since GitHub's results move. A repo its owner deletes is lost.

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

## What the numbers said before the rules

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

## The rules, measured

Rules were written on train and chosen between on dev. The test split has not been run. Direct labels on the withheld view, from [`reports/rules_dev.md`](reports/rules_dev.md) and [`reports/rules_train.md`](reports/rules_train.md):

| | Before | Now | Gained, lost |
|---|---|---|---|
| Entry file, dev | 15/45, 33.3% [21.4, 47.9] | 34/45, 75.6% [61.3, 85.8] | +19 −0 |
| Command, dev | 10/45, 22.2% [12.5, 36.3] | 28/45, 62.2% [47.6, 74.9] | +18 −0 |
| Runtime version, dev | 10/35, 28.6% [16.3, 45.1] | 16/35, 45.7% [30.5, 61.8] | +6 −0 |
| Entry file, train (in-sample) | 25/104, 24.0% [16.8, 33.1] | 80/104, 76.9% [68.0, 84.0] | +57 −2 |

On dev the framework lookup, which is told the framework, gets 15 of 45 entry files and 11 of 45 commands. Other groups on dev: script-mediated entry files went from 13 to 20 of 24 (+7 −0), and static repos stayed at 12 of 12. A draft that names a file that isn't there went from 45 to 0 of 96, 4 of them because a draft now says what's missing instead. Drafts that give up went from 10 to 4 of 108; all four now say what's missing where they used to name a file that isn't there.

What each rule is worth on dev, taking it out of the full set:

| Rule | Entry file | Anything else it changes | Verdict |
|---|---|---|---|
| imports: the file that imports the framework and makes the app | −14, p=0.0001 | 19 more targets exist; script entry files −4, p=0.12, the same 4 as hidden-python | kept |
| subfolders | −7, p=0.02 | 22 more targets exist; script entry files +4 −1 | kept |
| hidden-python: a root package.json doesn't hide a Python app | −6, p=0.03 | script entry files −4, p=0.12 | kept: 6 direct labels against 4 that are Node |
| django | −4, p=0.12 | 7 more targets exist; script entry files −1 | kept, within noise on labels |
| node-entry: the file that listens | −3, p=0.25 | 3 more targets exist | kept, within noise |
| gradio | −1, p=1 | 9 more targets exist | kept for the targets (p=0.004); no evidence on labels |
| npm-dev | 0 | script entry files +3, p=0.25; 5 more targets exist | kept, within noise |
| requires-python | 0 | runtime version +4, p=0.12 | kept, within noise |
| version files | scored across sources only | +3 −0 of 7 versions given by a Dockerfile (train +2 −1 of 8) | kept, within noise |
| no-placeholder | 0 | 4 drafts give up rather than name a missing file | kept; it's about honesty, and can't gain a label |
| not-one-app | 0 | flags 6 of 7 libraries and 9 of 10 multi-service repos, and 3 of 89 and 10 of 86 others | kept; many of the "others" do hold two services that no document mentions |
| Dockerfile, Procfile, README | | across sources: +2 −2 and +2 −3 of 39, train and dev; 0 answers where the code had none, on dev | **dropped** ([`reports/runfile_rules_dropped.md`](reports/runfile_rules_dropped.md)) |

Read these with care:

- Dev chose between variants (which of a Python and a Node app comes first, how to choose a version, whether run files come first, last, or not at all), and the ranking idea came from `headroom_train_dev.md`, which was written looking at dev. So the dev numbers are somewhat optimistic. Many rows are compared, with no correction.
- Python only, in effect. Direct labels on dev are 40 Python of 45. Nothing here is evidence about Node beyond script-mediated labels.
- Source files can't be withheld. 48 of 151 views still name the launch line in one, in a comment or a docstring (which the detector skips) or in code (which it doesn't).
- For 13 of 22 Flask repos on train and 6 of 10 on dev, the file is right and the launcher isn't: projects say `python app.py` or gunicorn. Cubby needs its own port, which `flask run --port` takes and `app.run()` usually doesn't, so the draft stays as it is and scores as wrong.
- A run file isn't the one right answer: 9 of the 28 train repos with a Dockerfile and a README name different files in each.
- Whether a drafted app starts was still not measured.

All 426 train and dev drafts, on both views, parse, and validate as written or once the settings they say are missing are added.

## Recommendation

Rules, and still no model. The remaining misses on dev's 45 direct labels are 10 wrong files, 1 not drafted, and 6 launchers; several of the files are repos with more than one app, where one command isn't the answer. Whether anything is left for a model can't be told from this data: the labels are noisy, the labeled repos are the documented ones, and the test split is small.

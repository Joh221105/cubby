# cubby init (all rules) on dev

108 repos. Rates are hits/n with 95% Wilson intervals; cells under 20 repos show only n. Frameworks have equal quotas, so overall numbers describe this mix, not GitHub. *Trivial* always answers the framework's most common train label of the same group. Nothing was installed, built, or started.

## Headline: direct labels, withheld view

A Dockerfile, Procfile, or README spells out what is started ("uvicorn app.main:app"). Those files, and every other that says how to run the project, are removed before the detector looks. How much still leaks is in withheld_leaks.json. Static repos aren't scored.

| Field | Accuracy | Trivial | Coverage | Accuracy when covered | Lenient accuracy |
|---|---|---|---|---|---|
| entrypoint | 34/45, 75.6% [61.3, 85.8] | 15/45, 33.3% [21.4, 47.9] | 33/45, 73.3% [59.0, 84.0] | 26/33, 78.8% [62.2, 89.3] | 36/45, 80.0% [66.2, 89.1] |
| command | 28/45, 62.2% [47.6, 74.9] | 11/45, 24.4% [14.2, 38.7] | 33/45, 73.3% [59.0, 84.0] | 20/33, 60.6% [43.7, 75.3] | 29/45, 64.4% [49.8, 76.8] |
| command_any_mode | 28/45, 62.2% [47.6, 74.9] | 11/45, 24.4% [14.2, 38.7] | 33/45, 73.3% [59.0, 84.0] | 20/33, 60.6% [43.7, 75.3] | 29/45, 64.4% [49.8, 76.8] |

## Script-mediated labels

A README or Dockerfile says "npm start" or "npm run dev", and package.json says what that means. The detector reads package.json too, so this partly measures agreement with itself. Its rule for version files is off. Static repos aren't scored.

| Field | Accuracy | Trivial | Coverage | Accuracy when covered | Lenient accuracy |
|---|---|---|---|---|---|
| entrypoint | 20/24, 83.3% [64.1, 93.3] | 15/24, 62.5% [42.7, 78.8] | 16/24, 66.7% [46.7, 82.0] | n=16 | 21/24, 87.5% [69.0, 95.7] |
| command | 7/24, 29.2% [14.9, 49.2] | 10/24, 41.7% [24.5, 61.2] | 16/24, 66.7% [46.7, 82.0] | n=16 | 15/24, 62.5% [42.7, 78.8] |
| command_any_mode | 19/24, 79.2% [59.5, 90.8] | 10/24, 41.7% [24.5, 61.2] | 16/24, 66.7% [46.7, 82.0] | n=16 | 20/24, 83.3% [64.1, 93.3] |

## Leaky labels

package.json is the only source. Not evidence of anything but consistency. Static repos aren't scored.

| Field | Accuracy | Trivial | Coverage | Accuracy when covered | Lenient accuracy |
|---|---|---|---|---|---|
| entrypoint | n=6 | n=6 | n=6 | n=6 | n=6 |
| command | n=6 | n=6 | n=6 | n=6 | n=6 |
| command_any_mode | n=6 | n=6 | n=6 | n=6 | n=6 |

## Diagnostics (direct labels, withheld view)

These follow almost entirely from the framework. Read them only against the trivial answer.

| Field | Accuracy | Trivial | Coverage | Accuracy when covered | Lenient accuracy |
|---|---|---|---|---|---|
| runtime_kind | 50/50, 100.0% [92.9, 100.0] | 50/50, 100.0% [92.9, 100.0] | 50/50, 100.0% [92.9, 100.0] | 50/50, 100.0% [92.9, 100.0] | 50/50, 100.0% [92.9, 100.0] |
| launch_type | 42/43, 97.7% [87.9, 99.6] | 42/43, 97.7% [87.9, 99.6] | 32/43, 74.4% [59.8, 85.1] | 32/32, 100.0% [89.3, 100.0] | 42/43, 97.7% [87.9, 99.6] |
| launcher | 31/45, 68.9% [54.3, 80.5] | 36/45, 80.0% [66.2, 89.1] | 33/45, 73.3% [59.0, 84.0] | 22/33, 66.7% [49.6, 80.2] | 31/45, 68.9% [54.3, 80.5] |
| port_handling | 30/32, 93.8% [79.9, 98.3] | 30/32, 93.8% [79.9, 98.3] | 30/32, 93.8% [79.9, 98.3] | 29/30, 96.7% [83.3, 99.4] | 30/32, 93.8% [79.9, 98.3] |
| runtime_version | 16/35, 45.7% [30.5, 61.8] | 16/35, 45.7% [30.5, 61.8] | 22/35, 62.9% [46.3, 76.8] | 13/22, 59.1% [38.7, 76.7] | 16/35, 45.7% [30.5, 61.8] |

## Every repo

*Gave up* is the share drafted without a launch command, saying what's missing (before these rules, with the placeholder `MyApp`). *Launch target exists* is over non-static repos: the file the drafted command starts is in the repo, or the package script is in package.json. It says nothing about whether the app runs, and a draft never names a file that isn't there, so a missing target is a draft that gave up. For the withheld view the draft is made from the withheld files but checked against the whole repo. A static draft's target exists by construction, so static repos are left out.

| View | Valid as written | Valid once filled in | Gave up | Launch target exists | ...where a command is labeled | ...where none is | Static repos called static |
|---|---|---|---|---|---|---|---|
| asis | 104/108, 96.3% [90.9, 98.6] | 108/108, 100.0% [96.6, 100.0] | 4/108, 3.7% [1.4, 9.1] | 92/96, 95.8% [89.8, 98.4] | 68/69, 98.6% [92.2, 99.7] | 24/27, 88.9% [71.9, 96.1] | n=12 |
| withheld | 95/108, 88.0% [80.5, 92.8] | 108/108, 100.0% [96.6, 100.0] | 13/108, 12.0% [7.2, 19.5] | 83/96, 86.5% [78.2, 91.9] | 61/69, 88.4% [78.8, 94.0] | 22/27, 81.5% [63.3, 91.8] | n=12 |

## By framework (direct labels, withheld view)

| Framework | Repos | entrypoint | command | command_any_mode |
|---|---:|---|---|---|
| django | 12 | n=4 | n=4 | n=4 |
| express | 12 | n=3 | n=3 | n=3 |
| fastapi | 12 | n=11 | n=11 | n=11 |
| flask | 12 | n=10 | n=10 | n=10 |
| gradio | 12 | n=5 | n=5 | n=5 |
| next | 12 | n=1 | n=1 | n=1 |
| streamlit | 12 | n=10 | n=10 | n=10 |
| vite | 12 | n=1 | n=1 | n=1 |
| all Python | 60 | 31/40, 77.5% [62.5, 87.7] | 25/40, 62.5% [47.0, 75.8] | 25/40, 62.5% [47.0, 75.8] |

## Why commands missed (direct labels)

| Category | Count | Frameworks |
|---|---:|---|
| right file, different launcher | 6 | flask 6 |
| wrong entry: same folder, and the guess exists too | 6 | fastapi 1, flask 2, gradio 2, streamlit 1 |
| wrong entry: the app is in another folder | 4 | flask 1, gradio 2, vite 1 |
| gave up: right runtime, no file to start | 1 | next 1 |

## Why commands missed (script-mediated labels)

| Category | Count | Frameworks |
|---|---:|---|
| dev or prod: same package, the other script | 12 | next 4, vite 8 |
| wrong runtime: python for node | 3 | fastapi 1, flask 2 |
| right file, different launcher | 1 | next 1 |
| wrong entry: the app is in another folder | 1 | django 1 |

# cubby init (all rules) on train

318 repos. Rates are hits/n with 95% Wilson intervals; cells under 20 repos show only n. Frameworks have equal quotas, so overall numbers describe this mix, not GitHub. *Trivial* always answers the framework's most common train label of the same group, so it is in-sample here. Nothing was installed, built, or started.

## Headline: direct labels, withheld view

A Dockerfile, Procfile, or README spells out what is started ("uvicorn app.main:app"). Those files, and every other that says how to run the project, are removed before the detector looks. How much still leaks is in withheld_leaks.json. Static repos aren't scored.

| Field | Accuracy | Trivial | Coverage | Accuracy when covered | Lenient accuracy |
|---|---|---|---|---|---|
| entrypoint | 80/104, 76.9% [68.0, 84.0] | 44/104, 42.3% [33.3, 51.9] | 81/104, 77.9% [69.0, 84.8] | 66/81, 81.5% [71.7, 88.4] | 90/104, 86.5% [78.7, 91.8] |
| command | 65/104, 62.5% [52.9, 71.2] | 37/104, 35.6% [27.0, 45.1] | 81/104, 77.9% [69.0, 84.8] | 51/81, 63.0% [52.1, 72.7] | 69/104, 66.3% [56.8, 74.7] |
| command_any_mode | 65/104, 62.5% [52.9, 71.2] | 37/104, 35.6% [27.0, 45.1] | 81/104, 77.9% [69.0, 84.8] | 51/81, 63.0% [52.1, 72.7] | 69/104, 66.3% [56.8, 74.7] |

## Script-mediated labels

A README or Dockerfile says "npm start" or "npm run dev", and package.json says what that means. The detector reads package.json too, so this partly measures agreement with itself. Its rule for version files is off. Static repos aren't scored.

| Field | Accuracy | Trivial | Coverage | Accuracy when covered | Lenient accuracy |
|---|---|---|---|---|---|
| entrypoint | 55/68, 80.9% [70.0, 88.5] | 47/68, 69.1% [57.4, 78.8] | 56/68, 82.4% [71.6, 89.6] | 50/56, 89.3% [78.5, 95.0] | 62/68, 91.2% [82.1, 95.9] |
| command | 16/68, 23.5% [15.0, 34.9] | 41/68, 60.3% [48.4, 71.1] | 56/68, 82.4% [71.6, 89.6] | 13/56, 23.2% [14.1, 35.8] | 38/68, 55.9% [44.1, 67.1] |
| command_any_mode | 52/68, 76.5% [65.1, 85.0] | 43/68, 63.2% [51.4, 73.7] | 56/68, 82.4% [71.6, 89.6] | 48/56, 85.7% [74.3, 92.6] | 59/68, 86.8% [76.7, 92.9] |

## Leaky labels

package.json is the only source. Not evidence of anything but consistency. Static repos aren't scored.

| Field | Accuracy | Trivial | Coverage | Accuracy when covered | Lenient accuracy |
|---|---|---|---|---|---|
| entrypoint | n=18 | n=18 | n=18 | n=16 | n=18 |
| command | n=18 | n=18 | n=18 | n=16 | n=18 |
| command_any_mode | n=18 | n=18 | n=18 | n=16 | n=18 |

## Diagnostics (direct labels, withheld view)

These follow almost entirely from the framework. Read them only against the trivial answer.

| Field | Accuracy | Trivial | Coverage | Accuracy when covered | Lenient accuracy |
|---|---|---|---|---|---|
| runtime_kind | 120/124, 96.8% [92.0, 98.7] | 121/124, 97.6% [93.1, 99.2] | 124/124, 100.0% [97.0, 100.0] | 120/124, 96.8% [92.0, 98.7] | 122/124, 98.4% [94.3, 99.6] |
| launch_type | 92/95, 96.8% [91.1, 98.9] | 95/95, 100.0% [96.1, 100.0] | 74/95, 77.9% [68.6, 85.1] | 74/74, 100.0% [95.1, 100.0] | 92/95, 96.8% [91.1, 98.9] |
| launcher | 72/104, 69.2% [59.8, 77.3] | 83/104, 79.8% [71.1, 86.4] | 81/104, 77.9% [69.0, 84.8] | 56/81, 69.1% [58.4, 78.1] | 75/104, 72.1% [62.8, 79.8] |
| port_handling | 63/67, 94.0% [85.6, 97.7] | 65/67, 97.0% [89.8, 99.2] | 64/67, 95.5% [87.6, 98.5] | 62/64, 96.9% [89.3, 99.1] | 63/67, 94.0% [85.6, 97.7] |
| runtime_version | 43/89, 48.3% [38.2, 58.5] | 39/89, 43.8% [34.0, 54.2] | 62/89, 69.7% [59.5, 78.2] | 32/62, 51.6% [39.4, 63.6] | 45/89, 50.6% [40.4, 60.7] |

## Every repo

*Gave up* is the share drafted without a launch command, saying what's missing (before these rules, with the placeholder `MyApp`). *Launch target exists* is over non-static repos: the file the drafted command starts is in the repo, or the package script is in package.json. It says nothing about whether the app runs, and a draft never names a file that isn't there, so a missing target is a draft that gave up. For the withheld view the draft is made from the withheld files but checked against the whole repo. A static draft's target exists by construction, so static repos are left out.

| View | Valid as written | Valid once filled in | Gave up | Launch target exists | ...where a command is labeled | ...where none is | Static repos called static |
|---|---|---|---|---|---|---|---|
| asis | 301/318, 94.7% [91.6, 96.6] | 318/318, 100.0% [98.8, 100.0] | 17/318, 5.3% [3.4, 8.4] | 265/282, 94.0% [90.6, 96.2] | 171/172, 99.4% [96.8, 99.9] | 94/110, 85.5% [77.7, 90.8] | 36/36, 100.0% [90.4, 100.0] |
| withheld | 262/318, 82.4% [77.8, 86.2] | 318/318, 100.0% [98.8, 100.0] | 56/318, 17.6% [13.8, 22.2] | 226/282, 80.1% [75.1, 84.4] | 143/172, 83.1% [76.8, 88.0] | 83/110, 75.5% [66.6, 82.5] | 36/36, 100.0% [90.4, 100.0] |

## By framework (direct labels, withheld view)

| Framework | Repos | entrypoint | command | command_any_mode |
|---|---:|---|---|---|
| django | 36 | n=13 | n=13 | n=13 |
| express | 36 | n=3 | n=3 | n=3 |
| fastapi | 35 | 20/26, 76.9% [57.9, 89.0] | 18/26, 69.2% [50.0, 83.5] | 18/26, 69.2% [50.0, 83.5] |
| flask | 35 | 15/22, 68.2% [47.3, 83.6] | 2/22, 9.1% [2.5, 27.8] | 2/22, 9.1% [2.5, 27.8] |
| gradio | 35 | n=19 | n=19 | n=19 |
| next | 35 | n=2 | n=2 | n=2 |
| streamlit | 36 | n=19 | n=19 | n=19 |
| vite | 34 | n=0 | n=0 | n=0 |
| all Python | 177 | 77/99, 77.8% [68.6, 84.8] | 62/99, 62.6% [52.8, 71.5] | 62/99, 62.6% [52.8, 71.5] |

## Why commands missed (direct labels)

| Category | Count | Frameworks |
|---|---:|---|
| right file, different launcher | 15 | fastapi 2, flask 13 |
| wrong entry: the app is in another folder | 10 | fastapi 4, flask 1, gradio 4, streamlit 1 |
| wrong entry: same folder, and the guess exists too | 8 | fastapi 1, flask 4, streamlit 3 |
| gave up: right runtime, no file to start | 2 | next 2 |
| root package.json hides a python app | 2 | fastapi 1, flask 1 |
| dependency list doesn't name the framework it uses (asgi) | 1 | gradio 1 |
| wrong runtime: python for node | 1 | flask 1 |

## Why commands missed (script-mediated labels)

| Category | Count | Frameworks |
|---|---:|---|
| dev or prod: same package, the other script | 36 | express 1, next 19, vite 16 |
| node: no start script, or a script that isn't a plain command | 12 | express 8, fastapi 2, next 1, vite 1 |
| right file, different launcher | 3 | next 1, streamlit 1, vite 1 |
| wrong entry: the app is in another folder | 1 | fastapi 1 |

# scaffold.Detect (rules) on train + dev

426 repos. Rates are hits/n with 95% Wilson intervals; cells under 20 repos show only n. Frameworks have equal quotas, so overall numbers describe this mix, not GitHub. *Trivial* always answers the framework's most common train label of the same group, so it is in-sample here. Nothing was installed, built, or started.

## Headline: direct labels

A Dockerfile, Procfile, or README spells out what is started ("uvicorn app.main:app"). The detector reads none of these. Static repos aren't scored.

| Field | Accuracy | Trivial | Coverage | Accuracy when covered | Lenient accuracy |
|---|---|---|---|---|---|
| entrypoint | 42/149, 28.2% [21.6, 35.9] | 59/149, 39.6% [32.1, 47.6] | 91/149, 61.1% [53.1, 68.5] | 41/91, 45.1% [35.2, 55.3] | 49/149, 32.9% [25.9, 40.8] |
| command | 26/149, 17.4% [12.2, 24.3] | 48/149, 32.2% [25.2, 40.1] | 91/149, 61.1% [53.1, 68.5] | 25/91, 27.5% [19.4, 37.4] | 29/149, 19.5% [13.9, 26.6] |
| command_any_mode | 27/149, 18.1% [12.8, 25.1] | 48/149, 32.2% [25.2, 40.1] | 91/149, 61.1% [53.1, 68.5] | 26/91, 28.6% [20.3, 38.6] | 29/149, 19.5% [13.9, 26.6] |

## Script-mediated labels

A README or Dockerfile says "npm start" or "npm run dev", and package.json says what that means. The detector reads package.json too, so this partly measures agreement with itself. Static repos aren't scored.

| Field | Accuracy | Trivial | Coverage | Accuracy when covered | Lenient accuracy |
|---|---|---|---|---|---|
| entrypoint | 62/92, 67.4% [57.3, 76.1] | 62/92, 67.4% [57.3, 76.1] | 72/92, 78.3% [68.8, 85.5] | 62/72, 86.1% [76.3, 92.3] | 68/92, 73.9% [64.1, 81.8] |
| command | 11/92, 12.0% [6.8, 20.2] | 51/92, 55.4% [45.3, 65.2] | 73/92, 79.3% [70.0, 86.4] | 11/73, 15.1% [8.6, 25.0] | 39/92, 42.4% [32.8, 52.6] |
| command_any_mode | 57/92, 62.0% [51.7, 71.2] | 53/92, 57.6% [47.4, 67.2] | 73/92, 79.3% [70.0, 86.4] | 57/73, 78.1% [67.3, 86.0] | 63/92, 68.5% [58.4, 77.1] |

## Leaky labels

package.json is the only source. Not evidence of anything but consistency. Static repos aren't scored.

| Field | Accuracy | Trivial | Coverage | Accuracy when covered | Lenient accuracy |
|---|---|---|---|---|---|
| entrypoint | 21/24, 87.5% [69.0, 95.7] | 17/24, 70.8% [50.8, 85.1] | 21/24, 87.5% [69.0, 95.7] | 21/21, 100.0% [84.5, 100.0] | 21/24, 87.5% [69.0, 95.7] |
| command | 15/24, 62.5% [42.7, 78.8] | 14/24, 58.3% [38.8, 75.5] | 21/24, 87.5% [69.0, 95.7] | 15/21, 71.4% [50.0, 86.2] | 15/24, 62.5% [42.7, 78.8] |
| command_any_mode | 21/24, 87.5% [69.0, 95.7] | 15/24, 62.5% [42.7, 78.8] | 21/24, 87.5% [69.0, 95.7] | 21/21, 100.0% [84.5, 100.0] | 21/24, 87.5% [69.0, 95.7] |

## Withheld view, direct labels

The same direct labels, with the files that say how to run the project removed. How much still leaks is measured in withheld_leaks.json. Static repos aren't scored.

| Field | Accuracy | Trivial | Coverage | Accuracy when covered | Lenient accuracy |
|---|---|---|---|---|---|
| entrypoint | 40/149, 26.8% [20.4, 34.5] | 59/149, 39.6% [32.1, 47.6] | 86/149, 57.7% [49.7, 65.4] | 39/86, 45.3% [35.3, 55.8] | 46/149, 30.9% [24.0, 38.7] |
| command | 25/149, 16.8% [11.6, 23.6] | 48/149, 32.2% [25.2, 40.1] | 86/149, 57.7% [49.7, 65.4] | 24/86, 27.9% [19.5, 38.2] | 26/149, 17.4% [12.2, 24.3] |
| command_any_mode | 25/149, 16.8% [11.6, 23.6] | 48/149, 32.2% [25.2, 40.1] | 86/149, 57.7% [49.7, 65.4] | 24/86, 27.9% [19.5, 38.2] | 26/149, 17.4% [12.2, 24.3] |

## Diagnostics (direct labels)

These follow almost entirely from the framework. Read them only against the trivial answer.

| Field | Accuracy | Trivial | Coverage | Accuracy when covered | Lenient accuracy |
|---|---|---|---|---|---|
| runtime_kind | 150/174, 86.2% [80.3, 90.6] | 171/174, 98.3% [95.1, 99.4] | 163/174, 93.7% [89.0, 96.4] | 150/163, 92.0% [86.8, 95.3] | 155/174, 89.1% [83.6, 92.9] |
| launch_type | 86/138, 62.3% [54.0, 70.0] | 137/138, 99.3% [96.0, 99.9] | 86/138, 62.3% [54.0, 70.0] | 86/86, 100.0% [95.7, 100.0] | 86/138, 62.3% [54.0, 70.0] |
| launcher | 74/149, 49.7% [41.7, 57.6] | 119/149, 79.9% [72.7, 85.5] | 91/149, 61.1% [53.1, 68.5] | 51/91, 56.0% [45.8, 65.8] | 79/149, 53.0% [45.0, 60.9] |
| port_handling | 63/99, 63.6% [53.8, 72.4] | 95/99, 96.0% [90.1, 98.4] | 62/99, 62.6% [52.8, 71.5] | 61/62, 98.4% [91.4, 99.7] | 63/99, 63.6% [53.8, 72.4] |
| runtime_version | 39/124, 31.5% [23.9, 40.1] | 55/124, 44.4% [35.9, 53.1] | 39/124, 31.5% [23.9, 40.1] | 11/39, 28.2% [16.5, 43.8] | 40/124, 32.3% [24.7, 40.9] |

## Every repo

*Gave up* is the share drafted with the placeholder command `MyApp`. *Launch target exists* is over non-static repos: the file the drafted command starts is in the repo, or the package script is in package.json. It says nothing about whether the app runs. For the withheld view the draft is made from the withheld files but checked against the whole repo. A static draft's target exists by construction, so static repos are left out.

| View | Schema valid | Gave up | Launch target exists | ...where a command is labeled | ...where none is |
|---|---|---|---|---|---|
| asis | 426/426, 100.0% [99.1, 100.0] | 44/426, 10.3% [7.8, 13.6] | 163/378, 43.1% [38.2, 48.2] | 129/241, 53.5% [47.2, 59.7] | 34/137, 24.8% [18.3, 32.7] |
| withheld | 426/426, 100.0% [99.1, 100.0] | 44/426, 10.3% [7.8, 13.6] | 99/378, 26.2% [22.0, 30.8] | 79/241, 32.8% [27.2, 38.9] | 20/137, 14.6% [9.7, 21.5] |

## By framework (direct labels, as `cubby init` sees the repo)

| Framework | Repos | entrypoint | command | command_any_mode |
|---|---:|---|---|---|
| django | 48 | n=17 | n=17 | n=17 |
| express | 48 | n=6 | n=6 | n=6 |
| fastapi | 47 | 12/37, 32.4% [19.6, 48.5] | 10/37, 27.0% [15.4, 43.0] | 10/37, 27.0% [15.4, 43.0] |
| flask | 47 | 15/32, 46.9% [30.9, 63.6] | 2/32, 6.2% [1.7, 20.1] | 2/32, 6.2% [1.7, 20.1] |
| gradio | 47 | 1/24, 4.2% [0.7, 20.2] | 1/24, 4.2% [0.7, 20.2] | 1/24, 4.2% [0.7, 20.2] |
| next | 47 | n=3 | n=3 | n=3 |
| streamlit | 48 | 11/29, 37.9% [22.7, 56.0] | 11/29, 37.9% [22.7, 56.0] | 11/29, 37.9% [22.7, 56.0] |
| vite | 46 | n=1 | n=1 | n=1 |
| all Python | 237 | 39/139, 28.1% [21.3, 36.0] | 24/139, 17.3% [11.9, 24.4] | 24/139, 17.3% [11.9, 24.4] |

## Why commands missed (direct labels)

| Category | Count | Frameworks |
|---|---:|---|
| wrong entry: the app is in another folder | 30 | express 1, fastapi 12, flask 5, gradio 1, next 1, streamlit 9, vite 1 |
| no rule for django | 16 | django 16 |
| no rule for gradio (guesses main.py) | 16 | gradio 16 |
| right file, different launcher | 15 | fastapi 2, flask 13 |
| wrong entry: same folder, and the guess doesn't exist | 15 | fastapi 3, flask 3, gradio 3, streamlit 6 |
| gave up: no dependency file or page where it looks | 8 | django 1, express 3, fastapi 3, streamlit 1 |
| root package.json hides a python app | 8 | fastapi 3, flask 3, gradio 2 |
| wrong entry: same folder, and the guess exists too | 5 | flask 3, gradio 1, streamlit 1 |
| dependency list doesn't name the framework it uses (asgi) | 4 | fastapi 4 |
| dependency list doesn't name the framework it uses (gunicorn) | 2 | flask 2 |
| dependency list doesn't name the framework it uses (streamlit) | 1 | streamlit 1 |
| dev or prod: same package, the other script | 1 | next 1 |
| node: no start script, or a script that isn't a plain command | 1 | next 1 |
| wrong runtime: python for node | 1 | flask 1 |

## Why commands missed (script-mediated labels)

| Category | Count | Frameworks |
|---|---:|---|
| dev or prod: same package, the other script | 46 | express 1, next 23, vite 22 |
| node: no start script, or a script that isn't a plain command | 15 | express 5, fastapi 3, next 5, vite 2 |
| gave up: no dependency file or page where it looks | 7 | express 5, vite 2 |
| right file, different launcher | 5 | next 2, streamlit 1, vite 2 |
| wrong entry: the app is in another folder | 3 | express 3 |
| root package.json hides a python app | 2 | django 1, fastapi 1 |
| wrong runtime: python for node | 2 | flask 2 |
| wrong runtime: static for node | 1 | express 1 |

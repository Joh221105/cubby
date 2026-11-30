# scaffold.Detect (rules) on test

108 repos. Rates are hits/n with 95% Wilson intervals; cells under 20 repos show only n. Frameworks have equal quotas, so overall numbers describe this mix, not GitHub. *Trivial* always answers the framework's most common train label of the same group. Nothing was installed, built, or started.

## Headline: direct labels

A Dockerfile, Procfile, or README spells out what is started ("uvicorn app.main:app"). The detector reads none of these. Static repos aren't scored.

| Field | Accuracy | Trivial | Coverage | Accuracy when covered | Lenient accuracy |
|---|---|---|---|---|---|
| entrypoint | 14/44, 31.8% [20.0, 46.6] | 17/44, 38.6% [25.7, 53.4] | 31/44, 70.5% [55.8, 81.8] | 14/31, 45.2% [29.2, 62.2] | 15/44, 34.1% [21.9, 48.9] |
| command | 10/44, 22.7% [12.8, 37.0] | 15/44, 34.1% [21.9, 48.9] | 31/44, 70.5% [55.8, 81.8] | 10/31, 32.3% [18.6, 49.9] | 11/44, 25.0% [14.6, 39.4] |
| command_any_mode | 10/44, 22.7% [12.8, 37.0] | 15/44, 34.1% [21.9, 48.9] | 31/44, 70.5% [55.8, 81.8] | 10/31, 32.3% [18.6, 49.9] | 11/44, 25.0% [14.6, 39.4] |

## Script-mediated labels

A README or Dockerfile says "npm start" or "npm run dev", and package.json says what that means. The detector reads package.json too, so this partly measures agreement with itself. Static repos aren't scored.

| Field | Accuracy | Trivial | Coverage | Accuracy when covered | Lenient accuracy |
|---|---|---|---|---|---|
| entrypoint | 15/20, 75.0% [53.1, 88.8] | 12/20, 60.0% [38.7, 78.1] | 15/20, 75.0% [53.1, 88.8] | n=15 | 15/20, 75.0% [53.1, 88.8] |
| command | 5/20, 25.0% [11.2, 46.9] | 8/20, 40.0% [21.9, 61.3] | 15/20, 75.0% [53.1, 88.8] | n=15 | 8/20, 40.0% [21.9, 61.3] |
| command_any_mode | 14/20, 70.0% [48.1, 85.5] | 9/20, 45.0% [25.8, 65.8] | 15/20, 75.0% [53.1, 88.8] | n=15 | 15/20, 75.0% [53.1, 88.8] |

## Leaky labels

package.json is the only source. Not evidence of anything but consistency. Static repos aren't scored.

| Field | Accuracy | Trivial | Coverage | Accuracy when covered | Lenient accuracy |
|---|---|---|---|---|---|
| entrypoint | n=8 | n=8 | n=8 | n=7 | n=8 |
| command | n=8 | n=8 | n=8 | n=7 | n=8 |
| command_any_mode | n=8 | n=8 | n=8 | n=7 | n=8 |

## Withheld view, direct labels

The same direct labels, with the files that say how to run the project removed. How much still leaks is measured in withheld_leaks.json. Static repos aren't scored.

| Field | Accuracy | Trivial | Coverage | Accuracy when covered | Lenient accuracy |
|---|---|---|---|---|---|
| entrypoint | 13/44, 29.5% [18.2, 44.2] | 17/44, 38.6% [25.7, 53.4] | 28/44, 63.6% [48.9, 76.2] | 13/28, 46.4% [29.5, 64.2] | 14/44, 31.8% [20.0, 46.6] |
| command | 9/44, 20.5% [11.2, 34.5] | 15/44, 34.1% [21.9, 48.9] | 28/44, 63.6% [48.9, 76.2] | 9/28, 32.1% [17.9, 50.7] | 9/44, 20.5% [11.2, 34.5] |
| command_any_mode | 9/44, 20.5% [11.2, 34.5] | 15/44, 34.1% [21.9, 48.9] | 28/44, 63.6% [48.9, 76.2] | 9/28, 32.1% [17.9, 50.7] | 10/44, 22.7% [12.8, 37.0] |

## Diagnostics (direct labels)

These follow almost entirely from the framework. Read them only against the trivial answer.

| Field | Accuracy | Trivial | Coverage | Accuracy when covered | Lenient accuracy |
|---|---|---|---|---|---|
| runtime_kind | 46/51, 90.2% [79.0, 95.7] | 50/51, 98.0% [89.7, 99.7] | 46/51, 90.2% [79.0, 95.7] | 46/46, 100.0% [92.3, 100.0] | 46/51, 90.2% [79.0, 95.7] |
| launch_type | 29/39, 74.4% [58.9, 85.4] | 39/39, 100.0% [91.0, 100.0] | 29/39, 74.4% [58.9, 85.4] | 29/29, 100.0% [88.3, 100.0] | 29/39, 74.4% [58.9, 85.4] |
| launcher | 25/44, 56.8% [42.2, 70.3] | 37/44, 84.1% [70.6, 92.1] | 31/44, 70.5% [55.8, 81.8] | 18/31, 58.1% [40.8, 73.6] | 26/44, 59.1% [44.4, 72.3] |
| port_handling | 20/25, 80.0% [60.9, 91.1] | 24/25, 96.0% [80.5, 99.3] | 20/25, 80.0% [60.9, 91.1] | 19/20, 95.0% [76.4, 99.1] | 20/25, 80.0% [60.9, 91.1] |
| runtime_version | 11/29, 37.9% [22.7, 56.0] | 9/29, 31.0% [17.3, 49.2] | 14/29, 48.3% [31.4, 65.6] | n=14 | 12/29, 41.4% [25.5, 59.3] |

## Every repo

*Gave up* is the share drafted with the placeholder command `MyApp`. *Launch target exists* is over non-static repos: the file the drafted command starts is in the repo, or the package script is in package.json. It says nothing about whether the app runs. For the withheld view the draft is made from the withheld files but checked against the whole repo. A static draft's target exists by construction, so static repos are left out.

| View | Schema valid | Gave up | Launch target exists | ...where a command is labeled | ...where none is |
|---|---|---|---|---|---|
| asis | 108/108, 100.0% [96.6, 100.0] | 20/108, 18.5% [12.3, 26.9] | 39/96, 40.6% [31.3, 50.6] | 32/64, 50.0% [38.1, 61.9] | 7/32, 21.9% [11.0, 38.8] |
| withheld | 108/108, 100.0% [96.6, 100.0] | 20/108, 18.5% [12.3, 26.9] | 22/96, 22.9% [15.6, 32.3] | 18/64, 28.1% [18.6, 40.1] | 4/32, 12.5% [5.0, 28.1] |

## By framework (direct labels, as `cubby init` sees the repo)

| Framework | Repos | entrypoint | command | command_any_mode |
|---|---:|---|---|---|
| django | 12 | n=3 | n=3 | n=3 |
| express | 12 | n=5 | n=5 | n=5 |
| fastapi | 12 | n=10 | n=10 | n=10 |
| flask | 12 | n=7 | n=7 | n=7 |
| gradio | 12 | n=11 | n=11 | n=11 |
| next | 12 | n=0 | n=0 | n=0 |
| streamlit | 12 | n=8 | n=8 | n=8 |
| vite | 12 | n=0 | n=0 | n=0 |
| all Python | 60 | 13/39, 33.3% [20.6, 49.0] | 9/39, 23.1% [12.6, 38.3] | 9/39, 23.1% [12.6, 38.3] |

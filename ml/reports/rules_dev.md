# What each rule is worth, on dev

108 repos. Rates are hits/n with 95% Wilson intervals (cells under 20 repos show hits/n only). *Paired* counts repos gained and lost against the row it's compared with, and the two-sided exact sign test on them. Many rows are compared, with no correction. The rule that reads version files is off, since labels come from them too. Entry file, command, and runtime version are direct labels on the withheld view; the rest are the full view.

## entry file

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 15/45, 33.3% [21.4, 47.9] | +0 −0, p=1 | +0 −19, p=3.8e-06 |
| all rules | 34/45, 75.6% [61.3, 85.8] | +19 −0, p=3.8e-06 | +0 −0, p=1 |
| all but imports | 20/45, 44.4% [30.9, 58.8] | +7 −2, p=0.18 | +0 −14, p=0.00012 |
| all but django | 30/45, 66.7% [52.1, 78.6] | +15 −0, p=6.1e-05 | +0 −4, p=0.12 |
| all but gradio | 33/45, 73.3% [59.0, 84.0] | +18 −0, p=7.6e-06 | +0 −1, p=1 |
| all but subfolders | 27/45, 60.0% [45.5, 73.0] | +12 −0, p=0.00049 | +0 −7, p=0.016 |
| all but hidden-python | 28/45, 62.2% [47.6, 74.9] | +15 −2, p=0.0023 | +0 −6, p=0.031 |
| all but npm-dev | 34/45, 75.6% [61.3, 85.8] | +19 −0, p=3.8e-06 | +0 −0, p=1 |
| all but node-entry | 31/45, 68.9% [54.3, 80.5] | +16 −0, p=3.1e-05 | +0 −3, p=0.25 |
| all but requires-python | 34/45, 75.6% [61.3, 85.8] | +19 −0, p=3.8e-06 | +0 −0, p=1 |
| all but no-placeholder | 34/45, 75.6% [61.3, 85.8] | +19 −0, p=3.8e-06 | +0 −0, p=1 |
| all but not-one-app | 34/45, 75.6% [61.3, 85.8] | +19 −0, p=3.8e-06 | +0 −0, p=1 |
| only imports | 21/45, 46.7% [32.9, 60.9] | +6 −0, p=0.031 | +0 −13, p=0.00024 |
| only django | 18/45, 40.0% [27.0, 54.5] | +3 −0, p=0.25 | +0 −16, p=3.1e-05 |
| only gradio | 16/45, 35.6% [23.2, 50.2] | +1 −0, p=1 | +0 −18, p=7.6e-06 |
| only subfolders | 13/45, 28.9% [17.7, 43.4] | +0 −2, p=0.5 | +0 −21, p=9.5e-07 |
| only hidden-python | 15/45, 33.3% [21.4, 47.9] | +0 −0, p=1 | +0 −19, p=3.8e-06 |
| only npm-dev | 15/45, 33.3% [21.4, 47.9] | +0 −0, p=1 | +0 −19, p=3.8e-06 |
| only node-entry | 16/45, 35.6% [23.2, 50.2] | +1 −0, p=1 | +0 −18, p=7.6e-06 |
| only requires-python | 15/45, 33.3% [21.4, 47.9] | +0 −0, p=1 | +0 −19, p=3.8e-06 |
| only no-placeholder | 15/45, 33.3% [21.4, 47.9] | +0 −0, p=1 | +0 −19, p=3.8e-06 |
| only not-one-app | 15/45, 33.3% [21.4, 47.9] | +0 −0, p=1 | +0 −19, p=3.8e-06 |

## command

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 10/45, 22.2% [12.5, 36.3] | +0 −0, p=1 | +0 −18, p=7.6e-06 |
| all rules | 28/45, 62.2% [47.6, 74.9] | +18 −0, p=7.6e-06 | +0 −0, p=1 |
| all but imports | 15/45, 33.3% [21.4, 47.9] | +7 −2, p=0.18 | +0 −13, p=0.00024 |
| all but django | 24/45, 53.3% [39.1, 67.1] | +14 −0, p=0.00012 | +0 −4, p=0.12 |
| all but gradio | 27/45, 60.0% [45.5, 73.0] | +17 −0, p=1.5e-05 | +0 −1, p=1 |
| all but subfolders | 21/45, 46.7% [32.9, 60.9] | +11 −0, p=0.00098 | +0 −7, p=0.016 |
| all but hidden-python | 22/45, 48.9% [35.0, 63.0] | +14 −2, p=0.0042 | +0 −6, p=0.031 |
| all but npm-dev | 28/45, 62.2% [47.6, 74.9] | +18 −0, p=7.6e-06 | +0 −0, p=1 |
| all but node-entry | 25/45, 55.6% [41.2, 69.1] | +15 −0, p=6.1e-05 | +0 −3, p=0.25 |
| all but requires-python | 28/45, 62.2% [47.6, 74.9] | +18 −0, p=7.6e-06 | +0 −0, p=1 |
| all but no-placeholder | 28/45, 62.2% [47.6, 74.9] | +18 −0, p=7.6e-06 | +0 −0, p=1 |
| all but not-one-app | 28/45, 62.2% [47.6, 74.9] | +18 −0, p=7.6e-06 | +0 −0, p=1 |
| only imports | 15/45, 33.3% [21.4, 47.9] | +5 −0, p=0.062 | +0 −13, p=0.00024 |
| only django | 13/45, 28.9% [17.7, 43.4] | +3 −0, p=0.25 | +0 −15, p=6.1e-05 |
| only gradio | 11/45, 24.4% [14.2, 38.7] | +1 −0, p=1 | +0 −17, p=1.5e-05 |
| only subfolders | 8/45, 17.8% [9.3, 31.3] | +0 −2, p=0.5 | +0 −20, p=1.9e-06 |
| only hidden-python | 10/45, 22.2% [12.5, 36.3] | +0 −0, p=1 | +0 −18, p=7.6e-06 |
| only npm-dev | 10/45, 22.2% [12.5, 36.3] | +0 −0, p=1 | +0 −18, p=7.6e-06 |
| only node-entry | 11/45, 24.4% [14.2, 38.7] | +1 −0, p=1 | +0 −17, p=1.5e-05 |
| only requires-python | 10/45, 22.2% [12.5, 36.3] | +0 −0, p=1 | +0 −18, p=7.6e-06 |
| only no-placeholder | 10/45, 22.2% [12.5, 36.3] | +0 −0, p=1 | +0 −18, p=7.6e-06 |
| only not-one-app | 10/45, 22.2% [12.5, 36.3] | +0 −0, p=1 | +0 −18, p=7.6e-06 |

## runtime version

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 10/35, 28.6% [16.3, 45.1] | +0 −0, p=1 | +0 −6, p=0.031 |
| all rules | 16/35, 45.7% [30.5, 61.8] | +6 −0, p=0.031 | +0 −0, p=1 |
| all but imports | 13/35, 37.1% [23.2, 53.7] | +3 −0, p=0.25 | +0 −3, p=0.25 |
| all but django | 15/35, 42.9% [28.0, 59.1] | +5 −0, p=0.062 | +0 −1, p=1 |
| all but gradio | 16/35, 45.7% [30.5, 61.8] | +6 −0, p=0.031 | +0 −0, p=1 |
| all but subfolders | 15/35, 42.9% [28.0, 59.1] | +5 −0, p=0.062 | +0 −1, p=1 |
| all but hidden-python | 13/35, 37.1% [23.2, 53.7] | +3 −0, p=0.25 | +0 −3, p=0.25 |
| all but npm-dev | 16/35, 45.7% [30.5, 61.8] | +6 −0, p=0.031 | +0 −0, p=1 |
| all but node-entry | 16/35, 45.7% [30.5, 61.8] | +6 −0, p=0.031 | +0 −0, p=1 |
| all but requires-python | 12/35, 34.3% [20.8, 50.8] | +2 −0, p=0.5 | +0 −4, p=0.12 |
| all but no-placeholder | 16/35, 45.7% [30.5, 61.8] | +6 −0, p=0.031 | +0 −0, p=1 |
| all but not-one-app | 16/35, 45.7% [30.5, 61.8] | +6 −0, p=0.031 | +0 −0, p=1 |
| only imports | 10/35, 28.6% [16.3, 45.1] | +0 −0, p=1 | +0 −6, p=0.031 |
| only django | 10/35, 28.6% [16.3, 45.1] | +0 −0, p=1 | +0 −6, p=0.031 |
| only gradio | 10/35, 28.6% [16.3, 45.1] | +0 −0, p=1 | +0 −6, p=0.031 |
| only subfolders | 10/35, 28.6% [16.3, 45.1] | +0 −0, p=1 | +0 −6, p=0.031 |
| only hidden-python | 10/35, 28.6% [16.3, 45.1] | +0 −0, p=1 | +0 −6, p=0.031 |
| only npm-dev | 10/35, 28.6% [16.3, 45.1] | +0 −0, p=1 | +0 −6, p=0.031 |
| only node-entry | 10/35, 28.6% [16.3, 45.1] | +0 −0, p=1 | +0 −6, p=0.031 |
| only requires-python | 13/35, 37.1% [23.2, 53.7] | +3 −0, p=0.25 | +0 −3, p=0.25 |
| only no-placeholder | 10/35, 28.6% [16.3, 45.1] | +0 −0, p=1 | +0 −6, p=0.031 |
| only not-one-app | 10/35, 28.6% [16.3, 45.1] | +0 −0, p=1 | +0 −6, p=0.031 |

## script: entry file

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 13/24, 54.2% [35.1, 72.1] | +0 −0, p=1 | +0 −7, p=0.016 |
| all rules | 20/24, 83.3% [64.1, 93.3] | +7 −0, p=0.016 | +0 −0, p=1 |
| all but imports | 24/24, 100.0% [86.2, 100.0] | +11 −0, p=0.00098 | +4 −0, p=0.12 |
| all but django | 21/24, 87.5% [69.0, 95.7] | +8 −0, p=0.0078 | +1 −0, p=1 |
| all but gradio | 20/24, 83.3% [64.1, 93.3] | +7 −0, p=0.016 | +0 −0, p=1 |
| all but subfolders | 17/24, 70.8% [50.8, 85.1] | +4 −0, p=0.12 | +1 −4, p=0.38 |
| all but hidden-python | 24/24, 100.0% [86.2, 100.0] | +11 −0, p=0.00098 | +4 −0, p=0.12 |
| all but npm-dev | 17/24, 70.8% [50.8, 85.1] | +4 −0, p=0.12 | +0 −3, p=0.25 |
| all but node-entry | 19/24, 79.2% [59.5, 90.8] | +6 −0, p=0.031 | +0 −1, p=1 |
| all but requires-python | 20/24, 83.3% [64.1, 93.3] | +7 −0, p=0.016 | +0 −0, p=1 |
| all but no-placeholder | 20/24, 83.3% [64.1, 93.3] | +7 −0, p=0.016 | +0 −0, p=1 |
| all but not-one-app | 20/24, 83.3% [64.1, 93.3] | +7 −0, p=0.016 | +0 −0, p=1 |
| only imports | 13/24, 54.2% [35.1, 72.1] | +0 −0, p=1 | +0 −7, p=0.016 |
| only django | 13/24, 54.2% [35.1, 72.1] | +0 −0, p=1 | +0 −7, p=0.016 |
| only gradio | 13/24, 54.2% [35.1, 72.1] | +0 −0, p=1 | +0 −7, p=0.016 |
| only subfolders | 19/24, 79.2% [59.5, 90.8] | +6 −0, p=0.031 | +3 −4, p=1 |
| only hidden-python | 13/24, 54.2% [35.1, 72.1] | +0 −0, p=1 | +0 −7, p=0.016 |
| only npm-dev | 17/24, 70.8% [50.8, 85.1] | +4 −0, p=0.12 | +1 −4, p=0.38 |
| only node-entry | 13/24, 54.2% [35.1, 72.1] | +0 −0, p=1 | +0 −7, p=0.016 |
| only requires-python | 13/24, 54.2% [35.1, 72.1] | +0 −0, p=1 | +0 −7, p=0.016 |
| only no-placeholder | 13/24, 54.2% [35.1, 72.1] | +0 −0, p=1 | +0 −7, p=0.016 |
| only not-one-app | 13/24, 54.2% [35.1, 72.1] | +0 −0, p=1 | +0 −7, p=0.016 |

## script: command, any mode

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 12/24, 50.0% [31.4, 68.6] | +0 −0, p=1 | +0 −7, p=0.016 |
| all rules | 19/24, 79.2% [59.5, 90.8] | +7 −0, p=0.016 | +0 −0, p=1 |
| all but imports | 23/24, 95.8% [79.8, 99.3] | +11 −0, p=0.00098 | +4 −0, p=0.12 |
| all but django | 20/24, 83.3% [64.1, 93.3] | +8 −0, p=0.0078 | +1 −0, p=1 |
| all but gradio | 19/24, 79.2% [59.5, 90.8] | +7 −0, p=0.016 | +0 −0, p=1 |
| all but subfolders | 16/24, 66.7% [46.7, 82.0] | +4 −0, p=0.12 | +1 −4, p=0.38 |
| all but hidden-python | 23/24, 95.8% [79.8, 99.3] | +11 −0, p=0.00098 | +4 −0, p=0.12 |
| all but npm-dev | 16/24, 66.7% [46.7, 82.0] | +4 −0, p=0.12 | +0 −3, p=0.25 |
| all but node-entry | 18/24, 75.0% [55.1, 88.0] | +6 −0, p=0.031 | +0 −1, p=1 |
| all but requires-python | 19/24, 79.2% [59.5, 90.8] | +7 −0, p=0.016 | +0 −0, p=1 |
| all but no-placeholder | 19/24, 79.2% [59.5, 90.8] | +7 −0, p=0.016 | +0 −0, p=1 |
| all but not-one-app | 19/24, 79.2% [59.5, 90.8] | +7 −0, p=0.016 | +0 −0, p=1 |
| only imports | 12/24, 50.0% [31.4, 68.6] | +0 −0, p=1 | +0 −7, p=0.016 |
| only django | 12/24, 50.0% [31.4, 68.6] | +0 −0, p=1 | +0 −7, p=0.016 |
| only gradio | 12/24, 50.0% [31.4, 68.6] | +0 −0, p=1 | +0 −7, p=0.016 |
| only subfolders | 18/24, 75.0% [55.1, 88.0] | +6 −0, p=0.031 | +3 −4, p=1 |
| only hidden-python | 12/24, 50.0% [31.4, 68.6] | +0 −0, p=1 | +0 −7, p=0.016 |
| only npm-dev | 16/24, 66.7% [46.7, 82.0] | +4 −0, p=0.12 | +1 −4, p=0.38 |
| only node-entry | 12/24, 50.0% [31.4, 68.6] | +0 −0, p=1 | +0 −7, p=0.016 |
| only requires-python | 12/24, 50.0% [31.4, 68.6] | +0 −0, p=1 | +0 −7, p=0.016 |
| only no-placeholder | 12/24, 50.0% [31.4, 68.6] | +0 −0, p=1 | +0 −7, p=0.016 |
| only not-one-app | 12/24, 50.0% [31.4, 68.6] | +0 −0, p=1 | +0 −7, p=0.016 |

## static called static

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 12/12 | +0 −0, p=1 | +0 −0, p=1 |
| all rules | 12/12 | +0 −0, p=1 | +0 −0, p=1 |
| all but imports | 12/12 | +0 −0, p=1 | +0 −0, p=1 |
| all but django | 12/12 | +0 −0, p=1 | +0 −0, p=1 |
| all but gradio | 12/12 | +0 −0, p=1 | +0 −0, p=1 |
| all but subfolders | 12/12 | +0 −0, p=1 | +0 −0, p=1 |
| all but hidden-python | 12/12 | +0 −0, p=1 | +0 −0, p=1 |
| all but npm-dev | 12/12 | +0 −0, p=1 | +0 −0, p=1 |
| all but node-entry | 12/12 | +0 −0, p=1 | +0 −0, p=1 |
| all but requires-python | 12/12 | +0 −0, p=1 | +0 −0, p=1 |
| all but no-placeholder | 12/12 | +0 −0, p=1 | +0 −0, p=1 |
| all but not-one-app | 12/12 | +0 −0, p=1 | +0 −0, p=1 |
| only imports | 12/12 | +0 −0, p=1 | +0 −0, p=1 |
| only django | 12/12 | +0 −0, p=1 | +0 −0, p=1 |
| only gradio | 12/12 | +0 −0, p=1 | +0 −0, p=1 |
| only subfolders | 12/12 | +0 −0, p=1 | +0 −0, p=1 |
| only hidden-python | 12/12 | +0 −0, p=1 | +0 −0, p=1 |
| only npm-dev | 12/12 | +0 −0, p=1 | +0 −0, p=1 |
| only node-entry | 12/12 | +0 −0, p=1 | +0 −0, p=1 |
| only requires-python | 12/12 | +0 −0, p=1 | +0 −0, p=1 |
| only no-placeholder | 12/12 | +0 −0, p=1 | +0 −0, p=1 |
| only not-one-app | 12/12 | +0 −0, p=1 | +0 −0, p=1 |

## target exists

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 41/96, 42.7% [33.3, 52.7] | +0 −0, p=1 | +0 −51, p=8.9e-16 |
| all rules | 92/96, 95.8% [89.8, 98.4] | +51 −0, p=8.9e-16 | +0 −0, p=1 |
| all but imports | 74/96, 77.1% [67.7, 84.4] | +34 −1, p=2.1e-09 | +1 −19, p=4e-05 |
| all but django | 85/96, 88.5% [80.6, 93.5] | +44 −0, p=1.1e-13 | +0 −7, p=0.016 |
| all but gradio | 83/96, 86.5% [78.2, 91.9] | +42 −0, p=4.5e-13 | +0 −9, p=0.0039 |
| all but subfolders | 70/96, 72.9% [63.3, 80.8] | +29 −0, p=3.7e-09 | +0 −22, p=4.8e-07 |
| all but hidden-python | 92/96, 95.8% [89.8, 98.4] | +51 −0, p=8.9e-16 | +1 −1, p=1 |
| all but npm-dev | 87/96, 90.6% [83.1, 95.0] | +46 −0, p=2.8e-14 | +0 −5, p=0.062 |
| all but node-entry | 89/96, 92.7% [85.7, 96.4] | +48 −0, p=7.1e-15 | +0 −3, p=0.25 |
| all but requires-python | 92/96, 95.8% [89.8, 98.4] | +51 −0, p=8.9e-16 | +0 −0, p=1 |
| all but no-placeholder | 92/96, 95.8% [89.8, 98.4] | +51 −0, p=8.9e-16 | +0 −0, p=1 |
| all but not-one-app | 92/96, 95.8% [89.8, 98.4] | +51 −0, p=8.9e-16 | +0 −0, p=1 |
| only imports | 48/96, 50.0% [40.2, 59.8] | +7 −0, p=0.016 | +0 −44, p=1.1e-13 |
| only django | 46/96, 47.9% [38.2, 57.8] | +5 −0, p=0.062 | +0 −46, p=2.8e-14 |
| only gradio | 44/96, 45.8% [36.2, 55.8] | +4 −1, p=0.38 | +0 −48, p=7.1e-15 |
| only subfolders | 55/96, 57.3% [47.3, 66.7] | +14 −0, p=0.00012 | +1 −38, p=1.5e-10 |
| only hidden-python | 41/96, 42.7% [33.3, 52.7] | +0 −0, p=1 | +0 −51, p=8.9e-16 |
| only npm-dev | 47/96, 49.0% [39.2, 58.8] | +6 −0, p=0.031 | +0 −45, p=5.7e-14 |
| only node-entry | 43/96, 44.8% [35.2, 54.7] | +2 −0, p=0.5 | +0 −49, p=3.6e-15 |
| only requires-python | 41/96, 42.7% [33.3, 52.7] | +0 −0, p=1 | +0 −51, p=8.9e-16 |
| only no-placeholder | 41/96, 42.7% [33.3, 52.7] | +0 −0, p=1 | +0 −51, p=8.9e-16 |
| only not-one-app | 41/96, 42.7% [33.3, 52.7] | +0 −0, p=1 | +0 −51, p=8.9e-16 |

## target is missing

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 45/96, 46.9% [37.2, 56.8] | +0 −0, p=1 | +45 −0, p=5.7e-14 |
| all rules | 0/96, 0.0% [0.0, 3.8] | +0 −45, p=5.7e-14 | +0 −0, p=1 |
| all but imports | 0/96, 0.0% [0.0, 3.8] | +0 −45, p=5.7e-14 | +0 −0, p=1 |
| all but django | 0/96, 0.0% [0.0, 3.8] | +0 −45, p=5.7e-14 | +0 −0, p=1 |
| all but gradio | 0/96, 0.0% [0.0, 3.8] | +0 −45, p=5.7e-14 | +0 −0, p=1 |
| all but subfolders | 0/96, 0.0% [0.0, 3.8] | +0 −45, p=5.7e-14 | +0 −0, p=1 |
| all but hidden-python | 0/96, 0.0% [0.0, 3.8] | +0 −45, p=5.7e-14 | +0 −0, p=1 |
| all but npm-dev | 1/96, 1.0% [0.2, 5.7] | +0 −44, p=1.1e-13 | +1 −0, p=1 |
| all but node-entry | 0/96, 0.0% [0.0, 3.8] | +0 −45, p=5.7e-14 | +0 −0, p=1 |
| all but requires-python | 0/96, 0.0% [0.0, 3.8] | +0 −45, p=5.7e-14 | +0 −0, p=1 |
| all but no-placeholder | 4/96, 4.2% [1.6, 10.2] | +0 −41, p=9.1e-13 | +4 −0, p=0.12 |
| all but not-one-app | 0/96, 0.0% [0.0, 3.8] | +0 −45, p=5.7e-14 | +0 −0, p=1 |
| only imports | 38/96, 39.6% [30.4, 49.6] | +0 −7, p=0.016 | +38 −0, p=7.3e-12 |
| only django | 40/96, 41.7% [32.3, 51.7] | +0 −5, p=0.062 | +40 −0, p=1.8e-12 |
| only gradio | 42/96, 43.8% [34.3, 53.7] | +1 −4, p=0.38 | +42 −0, p=4.5e-13 |
| only subfolders | 40/96, 41.7% [32.3, 51.7] | +3 −8, p=0.23 | +40 −0, p=1.8e-12 |
| only hidden-python | 45/96, 46.9% [37.2, 56.8] | +0 −0, p=1 | +45 −0, p=5.7e-14 |
| only npm-dev | 39/96, 40.6% [31.3, 50.6] | +0 −6, p=0.031 | +39 −0, p=3.6e-12 |
| only node-entry | 43/96, 44.8% [35.2, 54.7] | +0 −2, p=0.5 | +43 −0, p=2.3e-13 |
| only requires-python | 45/96, 46.9% [37.2, 56.8] | +0 −0, p=1 | +45 −0, p=5.7e-14 |
| only no-placeholder | 1/96, 1.0% [0.2, 5.7] | +0 −44, p=1.1e-13 | +1 −0, p=1 |
| only not-one-app | 45/96, 46.9% [37.2, 56.8] | +0 −0, p=1 | +45 −0, p=5.7e-14 |

## library: flagged

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 0/7 | +0 −0, p=1 | +0 −6, p=0.031 |
| all rules | 6/7 | +6 −0, p=0.031 | +0 −0, p=1 |
| all but imports | 6/7 | +6 −0, p=0.031 | +0 −0, p=1 |
| all but django | 5/7 | +5 −0, p=0.062 | +0 −1, p=1 |
| all but gradio | 6/7 | +6 −0, p=0.031 | +0 −0, p=1 |
| all but subfolders | 6/7 | +6 −0, p=0.031 | +0 −0, p=1 |
| all but hidden-python | 6/7 | +6 −0, p=0.031 | +0 −0, p=1 |
| all but npm-dev | 6/7 | +6 −0, p=0.031 | +0 −0, p=1 |
| all but node-entry | 6/7 | +6 −0, p=0.031 | +0 −0, p=1 |
| all but requires-python | 6/7 | +6 −0, p=0.031 | +0 −0, p=1 |
| all but no-placeholder | 6/7 | +6 −0, p=0.031 | +0 −0, p=1 |
| all but not-one-app | 0/7 | +0 −0, p=1 | +0 −6, p=0.031 |
| only imports | 0/7 | +0 −0, p=1 | +0 −6, p=0.031 |
| only django | 0/7 | +0 −0, p=1 | +0 −6, p=0.031 |
| only gradio | 0/7 | +0 −0, p=1 | +0 −6, p=0.031 |
| only subfolders | 0/7 | +0 −0, p=1 | +0 −6, p=0.031 |
| only hidden-python | 0/7 | +0 −0, p=1 | +0 −6, p=0.031 |
| only npm-dev | 0/7 | +0 −0, p=1 | +0 −6, p=0.031 |
| only node-entry | 0/7 | +0 −0, p=1 | +0 −6, p=0.031 |
| only requires-python | 0/7 | +0 −0, p=1 | +0 −6, p=0.031 |
| only no-placeholder | 0/7 | +0 −0, p=1 | +0 −6, p=0.031 |
| only not-one-app | 6/7 | +6 −0, p=0.031 | +0 −0, p=1 |

## library: flagged, of the rest

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 0/89, 0.0% [0.0, 4.1] | +0 −0, p=1 | +0 −3, p=0.25 |
| all rules | 3/89, 3.4% [1.2, 9.4] | +3 −0, p=0.25 | +0 −0, p=1 |
| all but imports | 2/89, 2.2% [0.6, 7.8] | +2 −0, p=0.5 | +0 −1, p=1 |
| all but django | 5/89, 5.6% [2.4, 12.5] | +5 −0, p=0.062 | +2 −0, p=0.5 |
| all but gradio | 3/89, 3.4% [1.2, 9.4] | +3 −0, p=0.25 | +0 −0, p=1 |
| all but subfolders | 8/89, 9.0% [4.6, 16.7] | +8 −0, p=0.0078 | +5 −0, p=0.062 |
| all but hidden-python | 2/89, 2.2% [0.6, 7.8] | +2 −0, p=0.5 | +0 −1, p=1 |
| all but npm-dev | 3/89, 3.4% [1.2, 9.4] | +3 −0, p=0.25 | +0 −0, p=1 |
| all but node-entry | 3/89, 3.4% [1.2, 9.4] | +3 −0, p=0.25 | +0 −0, p=1 |
| all but requires-python | 3/89, 3.4% [1.2, 9.4] | +3 −0, p=0.25 | +0 −0, p=1 |
| all but no-placeholder | 3/89, 3.4% [1.2, 9.4] | +3 −0, p=0.25 | +0 −0, p=1 |
| all but not-one-app | 0/89, 0.0% [0.0, 4.1] | +0 −0, p=1 | +0 −3, p=0.25 |
| only imports | 0/89, 0.0% [0.0, 4.1] | +0 −0, p=1 | +0 −3, p=0.25 |
| only django | 0/89, 0.0% [0.0, 4.1] | +0 −0, p=1 | +0 −3, p=0.25 |
| only gradio | 0/89, 0.0% [0.0, 4.1] | +0 −0, p=1 | +0 −3, p=0.25 |
| only subfolders | 0/89, 0.0% [0.0, 4.1] | +0 −0, p=1 | +0 −3, p=0.25 |
| only hidden-python | 0/89, 0.0% [0.0, 4.1] | +0 −0, p=1 | +0 −3, p=0.25 |
| only npm-dev | 0/89, 0.0% [0.0, 4.1] | +0 −0, p=1 | +0 −3, p=0.25 |
| only node-entry | 0/89, 0.0% [0.0, 4.1] | +0 −0, p=1 | +0 −3, p=0.25 |
| only requires-python | 0/89, 0.0% [0.0, 4.1] | +0 −0, p=1 | +0 −3, p=0.25 |
| only no-placeholder | 0/89, 0.0% [0.0, 4.1] | +0 −0, p=1 | +0 −3, p=0.25 |
| only not-one-app | 10/89, 11.2% [6.2, 19.5] | +10 −0, p=0.002 | +7 −0, p=0.016 |

## several services: flagged

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 0/10 | +0 −0, p=1 | +0 −9, p=0.0039 |
| all rules | 9/10 | +9 −0, p=0.0039 | +0 −0, p=1 |
| all but imports | 9/10 | +9 −0, p=0.0039 | +0 −0, p=1 |
| all but django | 9/10 | +9 −0, p=0.0039 | +0 −0, p=1 |
| all but gradio | 9/10 | +9 −0, p=0.0039 | +0 −0, p=1 |
| all but subfolders | 6/10 | +6 −0, p=0.031 | +0 −3, p=0.25 |
| all but hidden-python | 9/10 | +9 −0, p=0.0039 | +0 −0, p=1 |
| all but npm-dev | 9/10 | +9 −0, p=0.0039 | +0 −0, p=1 |
| all but node-entry | 9/10 | +9 −0, p=0.0039 | +0 −0, p=1 |
| all but requires-python | 9/10 | +9 −0, p=0.0039 | +0 −0, p=1 |
| all but no-placeholder | 9/10 | +9 −0, p=0.0039 | +0 −0, p=1 |
| all but not-one-app | 0/10 | +0 −0, p=1 | +0 −9, p=0.0039 |
| only imports | 0/10 | +0 −0, p=1 | +0 −9, p=0.0039 |
| only django | 0/10 | +0 −0, p=1 | +0 −9, p=0.0039 |
| only gradio | 0/10 | +0 −0, p=1 | +0 −9, p=0.0039 |
| only subfolders | 0/10 | +0 −0, p=1 | +0 −9, p=0.0039 |
| only hidden-python | 0/10 | +0 −0, p=1 | +0 −9, p=0.0039 |
| only npm-dev | 0/10 | +0 −0, p=1 | +0 −9, p=0.0039 |
| only node-entry | 0/10 | +0 −0, p=1 | +0 −9, p=0.0039 |
| only requires-python | 0/10 | +0 −0, p=1 | +0 −9, p=0.0039 |
| only no-placeholder | 0/10 | +0 −0, p=1 | +0 −9, p=0.0039 |
| only not-one-app | 6/10 | +6 −0, p=0.031 | +0 −3, p=0.25 |

## several services: flagged, of the rest

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 0/86, 0.0% [0.0, 4.3] | +0 −0, p=1 | +0 −10, p=0.002 |
| all rules | 10/86, 11.6% [6.4, 20.1] | +10 −0, p=0.002 | +0 −0, p=1 |
| all but imports | 10/86, 11.6% [6.4, 20.1] | +10 −0, p=0.002 | +0 −0, p=1 |
| all but django | 9/86, 10.5% [5.6, 18.7] | +9 −0, p=0.0039 | +0 −1, p=1 |
| all but gradio | 10/86, 11.6% [6.4, 20.1] | +10 −0, p=0.002 | +0 −0, p=1 |
| all but subfolders | 10/86, 11.6% [6.4, 20.1] | +10 −0, p=0.002 | +0 −0, p=1 |
| all but hidden-python | 10/86, 11.6% [6.4, 20.1] | +10 −0, p=0.002 | +0 −0, p=1 |
| all but npm-dev | 10/86, 11.6% [6.4, 20.1] | +10 −0, p=0.002 | +0 −0, p=1 |
| all but node-entry | 10/86, 11.6% [6.4, 20.1] | +10 −0, p=0.002 | +0 −0, p=1 |
| all but requires-python | 10/86, 11.6% [6.4, 20.1] | +10 −0, p=0.002 | +0 −0, p=1 |
| all but no-placeholder | 10/86, 11.6% [6.4, 20.1] | +10 −0, p=0.002 | +0 −0, p=1 |
| all but not-one-app | 0/86, 0.0% [0.0, 4.3] | +0 −0, p=1 | +0 −10, p=0.002 |
| only imports | 0/86, 0.0% [0.0, 4.3] | +0 −0, p=1 | +0 −10, p=0.002 |
| only django | 0/86, 0.0% [0.0, 4.3] | +0 −0, p=1 | +0 −10, p=0.002 |
| only gradio | 0/86, 0.0% [0.0, 4.3] | +0 −0, p=1 | +0 −10, p=0.002 |
| only subfolders | 0/86, 0.0% [0.0, 4.3] | +0 −0, p=1 | +0 −10, p=0.002 |
| only hidden-python | 0/86, 0.0% [0.0, 4.3] | +0 −0, p=1 | +0 −10, p=0.002 |
| only npm-dev | 0/86, 0.0% [0.0, 4.3] | +0 −0, p=1 | +0 −10, p=0.002 |
| only node-entry | 0/86, 0.0% [0.0, 4.3] | +0 −0, p=1 | +0 −10, p=0.002 |
| only requires-python | 0/86, 0.0% [0.0, 4.3] | +0 −0, p=1 | +0 −10, p=0.002 |
| only no-placeholder | 0/86, 0.0% [0.0, 4.3] | +0 −0, p=1 | +0 −10, p=0.002 |
| only not-one-app | 9/86, 10.5% [5.6, 18.7] | +9 −0, p=0.0039 | +0 −1, p=1 |

## entry file, where not flagged

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 15/29, 51.7% [34.4, 68.6] |  |  |
| all rules | 26/33, 78.8% [62.2, 89.3] |  |  |
| all but imports | 18/24, 75.0% [55.1, 88.0] |  |  |
| all but django | 22/29, 75.9% [57.9, 87.8] |  |  |
| all but gradio | 25/31, 80.6% [63.7, 90.8] |  |  |
| all but subfolders | 22/26, 84.6% [66.5, 93.8] |  |  |
| all but hidden-python | 26/33, 78.8% [62.2, 89.3] |  |  |
| all but npm-dev | 26/33, 78.8% [62.2, 89.3] |  |  |
| all but node-entry | 25/32, 78.1% [61.2, 89.0] |  |  |
| all but requires-python | 26/33, 78.8% [62.2, 89.3] |  |  |
| all but no-placeholder | 26/33, 78.8% [62.2, 89.3] |  |  |
| all but not-one-app | 34/44, 77.3% [63.0, 87.2] |  |  |
| only imports | 21/30, 70.0% [52.1, 83.3] |  |  |
| only django | 18/32, 56.2% [39.3, 71.8] |  |  |
| only gradio | 16/32, 50.0% [33.6, 66.4] |  |  |
| only subfolders | 13/28, 46.4% [29.5, 64.2] |  |  |
| only hidden-python | 15/29, 51.7% [34.4, 68.6] |  |  |
| only npm-dev | 15/29, 51.7% [34.4, 68.6] |  |  |
| only node-entry | 16/30, 53.3% [36.1, 69.8] |  |  |
| only requires-python | 15/29, 51.7% [34.4, 68.6] |  |  |
| only no-placeholder | 15/19 |  |  |
| only not-one-app | 13/19 |  |  |

## gave up

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 10/108, 9.3% [5.1, 16.2] | +0 −0, p=1 | +10 −4, p=0.18 |
| all rules | 4/108, 3.7% [1.4, 9.1] | +4 −10, p=0.18 | +0 −0, p=1 |
| all but imports | 22/108, 20.4% [13.9, 28.9] | +21 −9, p=0.043 | +19 −1, p=4e-05 |
| all but django | 11/108, 10.2% [5.8, 17.3] | +10 −9, p=1 | +7 −0, p=0.016 |
| all but gradio | 13/108, 12.0% [7.2, 19.5] | +12 −9, p=0.66 | +9 −0, p=0.0039 |
| all but subfolders | 26/108, 24.1% [17.0, 32.9] | +17 −1, p=0.00014 | +22 −0, p=4.8e-07 |
| all but hidden-python | 4/108, 3.7% [1.4, 9.1] | +4 −10, p=0.18 | +1 −1, p=1 |
| all but npm-dev | 8/108, 7.4% [3.8, 13.9] | +8 −10, p=0.81 | +4 −0, p=0.12 |
| all but node-entry | 7/108, 6.5% [3.2, 12.8] | +6 −9, p=0.61 | +3 −0, p=0.25 |
| all but requires-python | 4/108, 3.7% [1.4, 9.1] | +4 −10, p=0.18 | +0 −0, p=1 |
| all but no-placeholder | 0/108, 0.0% [0.0, 3.4] | +0 −10, p=0.002 | +0 −4, p=0.12 |
| all but not-one-app | 4/108, 3.7% [1.4, 9.1] | +4 −10, p=0.18 | +0 −0, p=1 |
| only imports | 10/108, 9.3% [5.1, 16.2] | +0 −0, p=1 | +10 −4, p=0.18 |
| only django | 10/108, 9.3% [5.1, 16.2] | +0 −0, p=1 | +10 −4, p=0.18 |
| only gradio | 10/108, 9.3% [5.1, 16.2] | +0 −0, p=1 | +10 −4, p=0.18 |
| only subfolders | 1/108, 0.9% [0.2, 5.1] | +0 −9, p=0.0039 | +1 −4, p=0.38 |
| only hidden-python | 10/108, 9.3% [5.1, 16.2] | +0 −0, p=1 | +10 −4, p=0.18 |
| only npm-dev | 10/108, 9.3% [5.1, 16.2] | +0 −0, p=1 | +10 −4, p=0.18 |
| only node-entry | 10/108, 9.3% [5.1, 16.2] | +0 −0, p=1 | +10 −4, p=0.18 |
| only requires-python | 10/108, 9.3% [5.1, 16.2] | +0 −0, p=1 | +10 −4, p=0.18 |
| only no-placeholder | 54/108, 50.0% [40.7, 59.3] | +44 −0, p=1.1e-13 | +50 −0, p=1.8e-15 |
| only not-one-app | 10/108, 9.3% [5.1, 16.2] | +0 −0, p=1 | +10 −4, p=0.18 |

## Version files, across sources

Scored only where a Dockerfile also gives a version, in the full tree. *Without* is all rules but this one.

| Reads | Scored on | Repos | Without | With | Paired |
|---|---|---:|---:|---:|---|
| version files | Dockerfile | 7 | 4 | 7 | +3 −0, p=0.25 |

# What each rule is worth, on train

318 repos. Rates are hits/n with 95% Wilson intervals (cells under 20 repos show hits/n only). *Paired* counts repos gained and lost against the row it's compared with, and the two-sided exact sign test on them. Many rows are compared, with no correction. The rule that reads version files is off, since labels come from them too. Entry file, command, and runtime version are direct labels on the withheld view; the rest are the full view.

## entry file

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 25/104, 24.0% [16.8, 33.1] | +0 −0, p=1 | +2 −57, p=6.1e-15 |
| all rules | 80/104, 76.9% [68.0, 84.0] | +57 −2, p=6.1e-15 | +0 −0, p=1 |
| all but imports | 45/104, 43.3% [34.2, 52.9] | +21 −1, p=1.1e-05 | +2 −37, p=2.8e-09 |
| all but django | 67/104, 64.4% [54.9, 73.0] | +44 −2, p=3.1e-11 | +0 −13, p=0.00024 |
| all but gradio | 69/104, 66.3% [56.8, 74.7] | +45 −1, p=1.3e-12 | +2 −13, p=0.0074 |
| all but subfolders | 68/104, 65.4% [55.8, 73.8] | +44 −1, p=2.6e-12 | +2 −14, p=0.0042 |
| all but hidden-python | 67/104, 64.4% [54.9, 73.0] | +45 −3, p=1.3e-10 | +0 −13, p=0.00024 |
| all but npm-dev | 80/104, 76.9% [68.0, 84.0] | +57 −2, p=6.1e-15 | +0 −0, p=1 |
| all but node-entry | 78/104, 75.0% [65.9, 82.3] | +55 −2, p=2.3e-14 | +0 −2, p=0.5 |
| all but requires-python | 80/104, 76.9% [68.0, 84.0] | +57 −2, p=6.1e-15 | +0 −0, p=1 |
| all but no-placeholder | 80/104, 76.9% [68.0, 84.0] | +57 −2, p=6.1e-15 | +0 −0, p=1 |
| all but not-one-app | 80/104, 76.9% [68.0, 84.0] | +57 −2, p=6.1e-15 | +0 −0, p=1 |
| only imports | 42/104, 40.4% [31.5, 50.0] | +18 −1, p=7.6e-05 | +1 −39, p=7.5e-11 |
| only django | 36/104, 34.6% [26.2, 44.2] | +11 −0, p=0.00098 | +2 −46, p=8.4e-12 |
| only gradio | 33/104, 31.7% [23.6, 41.2] | +8 −0, p=0.0078 | +2 −49, p=1.2e-12 |
| only subfolders | 25/104, 24.0% [16.8, 33.1] | +1 −1, p=1 | +2 −57, p=6.1e-15 |
| only hidden-python | 25/104, 24.0% [16.8, 33.1] | +0 −0, p=1 | +2 −57, p=6.1e-15 |
| only npm-dev | 25/104, 24.0% [16.8, 33.1] | +0 −0, p=1 | +2 −57, p=6.1e-15 |
| only node-entry | 26/104, 25.0% [17.7, 34.1] | +1 −0, p=1 | +2 −56, p=1.2e-14 |
| only requires-python | 25/104, 24.0% [16.8, 33.1] | +0 −0, p=1 | +2 −57, p=6.1e-15 |
| only no-placeholder | 25/104, 24.0% [16.8, 33.1] | +0 −0, p=1 | +2 −57, p=6.1e-15 |
| only not-one-app | 25/104, 24.0% [16.8, 33.1] | +0 −0, p=1 | +2 −57, p=6.1e-15 |

## command

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 15/104, 14.4% [8.9, 22.4] | +0 −0, p=1 | +1 −51, p=2.4e-14 |
| all rules | 65/104, 62.5% [52.9, 71.2] | +51 −1, p=2.4e-14 | +0 −0, p=1 |
| all but imports | 35/104, 33.7% [25.3, 43.2] | +21 −1, p=1.1e-05 | +1 −31, p=1.5e-08 |
| all but django | 52/104, 50.0% [40.6, 59.4] | +38 −1, p=1.5e-10 | +0 −13, p=0.00024 |
| all but gradio | 53/104, 51.0% [41.5, 60.4] | +38 −0, p=7.3e-12 | +1 −13, p=0.0018 |
| all but subfolders | 54/104, 51.9% [42.4, 61.3] | +39 −0, p=3.6e-12 | +2 −13, p=0.0074 |
| all but hidden-python | 53/104, 51.0% [41.5, 60.4] | +40 −2, p=4.1e-10 | +0 −12, p=0.00049 |
| all but npm-dev | 65/104, 62.5% [52.9, 71.2] | +51 −1, p=2.4e-14 | +0 −0, p=1 |
| all but node-entry | 63/104, 60.6% [51.0, 69.4] | +49 −1, p=9.1e-14 | +0 −2, p=0.5 |
| all but requires-python | 65/104, 62.5% [52.9, 71.2] | +51 −1, p=2.4e-14 | +0 −0, p=1 |
| all but no-placeholder | 65/104, 62.5% [52.9, 71.2] | +51 −1, p=2.4e-14 | +0 −0, p=1 |
| all but not-one-app | 65/104, 62.5% [52.9, 71.2] | +51 −1, p=2.4e-14 | +0 −0, p=1 |
| only imports | 29/104, 27.9% [20.2, 37.2] | +14 −0, p=0.00012 | +1 −37, p=2.8e-10 |
| only django | 26/104, 25.0% [17.7, 34.1] | +11 −0, p=0.00098 | +1 −40, p=3.8e-11 |
| only gradio | 23/104, 22.1% [15.2, 31.0] | +8 −0, p=0.0078 | +1 −43, p=5.1e-12 |
| only subfolders | 15/104, 14.4% [8.9, 22.4] | +1 −1, p=1 | +1 −51, p=2.4e-14 |
| only hidden-python | 15/104, 14.4% [8.9, 22.4] | +0 −0, p=1 | +1 −51, p=2.4e-14 |
| only npm-dev | 15/104, 14.4% [8.9, 22.4] | +0 −0, p=1 | +1 −51, p=2.4e-14 |
| only node-entry | 16/104, 15.4% [9.7, 23.5] | +1 −0, p=1 | +1 −50, p=4.6e-14 |
| only requires-python | 15/104, 14.4% [8.9, 22.4] | +0 −0, p=1 | +1 −51, p=2.4e-14 |
| only no-placeholder | 15/104, 14.4% [8.9, 22.4] | +0 −0, p=1 | +1 −51, p=2.4e-14 |
| only not-one-app | 15/104, 14.4% [8.9, 22.4] | +0 −0, p=1 | +1 −51, p=2.4e-14 |

## runtime version

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 28/89, 31.5% [22.8, 41.7] | +0 −0, p=1 | +0 −15, p=6.1e-05 |
| all rules | 43/89, 48.3% [38.2, 58.5] | +15 −0, p=6.1e-05 | +0 −0, p=1 |
| all but imports | 35/89, 39.3% [29.8, 49.7] | +11 −4, p=0.12 | +0 −8, p=0.0078 |
| all but django | 43/89, 48.3% [38.2, 58.5] | +15 −0, p=6.1e-05 | +0 −0, p=1 |
| all but gradio | 43/89, 48.3% [38.2, 58.5] | +15 −0, p=6.1e-05 | +0 −0, p=1 |
| all but subfolders | 38/89, 42.7% [32.9, 53.1] | +10 −0, p=0.002 | +0 −5, p=0.062 |
| all but hidden-python | 35/89, 39.3% [29.8, 49.7] | +11 −4, p=0.12 | +0 −8, p=0.0078 |
| all but npm-dev | 43/89, 48.3% [38.2, 58.5] | +15 −0, p=6.1e-05 | +0 −0, p=1 |
| all but node-entry | 43/89, 48.3% [38.2, 58.5] | +15 −0, p=6.1e-05 | +0 −0, p=1 |
| all but requires-python | 34/89, 38.2% [28.8, 48.6] | +6 −0, p=0.031 | +0 −9, p=0.0039 |
| all but no-placeholder | 43/89, 48.3% [38.2, 58.5] | +15 −0, p=6.1e-05 | +0 −0, p=1 |
| all but not-one-app | 43/89, 48.3% [38.2, 58.5] | +15 −0, p=6.1e-05 | +0 −0, p=1 |
| only imports | 28/89, 31.5% [22.8, 41.7] | +0 −0, p=1 | +0 −15, p=6.1e-05 |
| only django | 28/89, 31.5% [22.8, 41.7] | +0 −0, p=1 | +0 −15, p=6.1e-05 |
| only gradio | 28/89, 31.5% [22.8, 41.7] | +0 −0, p=1 | +0 −15, p=6.1e-05 |
| only subfolders | 27/89, 30.3% [21.8, 40.5] | +3 −4, p=1 | +0 −16, p=3.1e-05 |
| only hidden-python | 28/89, 31.5% [22.8, 41.7] | +0 −0, p=1 | +0 −15, p=6.1e-05 |
| only npm-dev | 28/89, 31.5% [22.8, 41.7] | +0 −0, p=1 | +0 −15, p=6.1e-05 |
| only node-entry | 28/89, 31.5% [22.8, 41.7] | +0 −0, p=1 | +0 −15, p=6.1e-05 |
| only requires-python | 36/89, 40.4% [30.9, 50.8] | +8 −0, p=0.0078 | +0 −7, p=0.016 |
| only no-placeholder | 28/89, 31.5% [22.8, 41.7] | +0 −0, p=1 | +0 −15, p=6.1e-05 |
| only not-one-app | 28/89, 31.5% [22.8, 41.7] | +0 −0, p=1 | +0 −15, p=6.1e-05 |

## script: entry file

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 49/68, 72.1% [60.4, 81.3] | +0 −0, p=1 | +0 −6, p=0.031 |
| all rules | 55/68, 80.9% [70.0, 88.5] | +6 −0, p=0.031 | +0 −0, p=1 |
| all but imports | 55/68, 80.9% [70.0, 88.5] | +6 −0, p=0.031 | +0 −0, p=1 |
| all but django | 55/68, 80.9% [70.0, 88.5] | +6 −0, p=0.031 | +0 −0, p=1 |
| all but gradio | 55/68, 80.9% [70.0, 88.5] | +6 −0, p=0.031 | +0 −0, p=1 |
| all but subfolders | 52/68, 76.5% [65.1, 85.0] | +3 −0, p=0.25 | +0 −3, p=0.25 |
| all but hidden-python | 55/68, 80.9% [70.0, 88.5] | +6 −0, p=0.031 | +0 −0, p=1 |
| all but npm-dev | 52/68, 76.5% [65.1, 85.0] | +3 −0, p=0.25 | +0 −3, p=0.25 |
| all but node-entry | 55/68, 80.9% [70.0, 88.5] | +6 −0, p=0.031 | +0 −0, p=1 |
| all but requires-python | 55/68, 80.9% [70.0, 88.5] | +6 −0, p=0.031 | +0 −0, p=1 |
| all but no-placeholder | 55/68, 80.9% [70.0, 88.5] | +6 −0, p=0.031 | +0 −0, p=1 |
| all but not-one-app | 55/68, 80.9% [70.0, 88.5] | +6 −0, p=0.031 | +0 −0, p=1 |
| only imports | 49/68, 72.1% [60.4, 81.3] | +0 −0, p=1 | +0 −6, p=0.031 |
| only django | 49/68, 72.1% [60.4, 81.3] | +0 −0, p=1 | +0 −6, p=0.031 |
| only gradio | 49/68, 72.1% [60.4, 81.3] | +0 −0, p=1 | +0 −6, p=0.031 |
| only subfolders | 52/68, 76.5% [65.1, 85.0] | +3 −0, p=0.25 | +0 −3, p=0.25 |
| only hidden-python | 49/68, 72.1% [60.4, 81.3] | +0 −0, p=1 | +0 −6, p=0.031 |
| only npm-dev | 52/68, 76.5% [65.1, 85.0] | +3 −0, p=0.25 | +0 −3, p=0.25 |
| only node-entry | 49/68, 72.1% [60.4, 81.3] | +0 −0, p=1 | +0 −6, p=0.031 |
| only requires-python | 49/68, 72.1% [60.4, 81.3] | +0 −0, p=1 | +0 −6, p=0.031 |
| only no-placeholder | 49/68, 72.1% [60.4, 81.3] | +0 −0, p=1 | +0 −6, p=0.031 |
| only not-one-app | 49/68, 72.1% [60.4, 81.3] | +0 −0, p=1 | +0 −6, p=0.031 |

## script: command, any mode

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 45/68, 66.2% [54.3, 76.3] | +0 −0, p=1 | +0 −7, p=0.016 |
| all rules | 52/68, 76.5% [65.1, 85.0] | +7 −0, p=0.016 | +0 −0, p=1 |
| all but imports | 52/68, 76.5% [65.1, 85.0] | +7 −0, p=0.016 | +0 −0, p=1 |
| all but django | 52/68, 76.5% [65.1, 85.0] | +7 −0, p=0.016 | +0 −0, p=1 |
| all but gradio | 52/68, 76.5% [65.1, 85.0] | +7 −0, p=0.016 | +0 −0, p=1 |
| all but subfolders | 49/68, 72.1% [60.4, 81.3] | +4 −0, p=0.12 | +0 −3, p=0.25 |
| all but hidden-python | 52/68, 76.5% [65.1, 85.0] | +7 −0, p=0.016 | +0 −0, p=1 |
| all but npm-dev | 48/68, 70.6% [58.9, 80.1] | +3 −0, p=0.25 | +0 −4, p=0.12 |
| all but node-entry | 52/68, 76.5% [65.1, 85.0] | +7 −0, p=0.016 | +0 −0, p=1 |
| all but requires-python | 52/68, 76.5% [65.1, 85.0] | +7 −0, p=0.016 | +0 −0, p=1 |
| all but no-placeholder | 52/68, 76.5% [65.1, 85.0] | +7 −0, p=0.016 | +0 −0, p=1 |
| all but not-one-app | 52/68, 76.5% [65.1, 85.0] | +7 −0, p=0.016 | +0 −0, p=1 |
| only imports | 45/68, 66.2% [54.3, 76.3] | +0 −0, p=1 | +0 −7, p=0.016 |
| only django | 45/68, 66.2% [54.3, 76.3] | +0 −0, p=1 | +0 −7, p=0.016 |
| only gradio | 45/68, 66.2% [54.3, 76.3] | +0 −0, p=1 | +0 −7, p=0.016 |
| only subfolders | 48/68, 70.6% [58.9, 80.1] | +3 −0, p=0.25 | +0 −4, p=0.12 |
| only hidden-python | 45/68, 66.2% [54.3, 76.3] | +0 −0, p=1 | +0 −7, p=0.016 |
| only npm-dev | 49/68, 72.1% [60.4, 81.3] | +4 −0, p=0.12 | +0 −3, p=0.25 |
| only node-entry | 45/68, 66.2% [54.3, 76.3] | +0 −0, p=1 | +0 −7, p=0.016 |
| only requires-python | 45/68, 66.2% [54.3, 76.3] | +0 −0, p=1 | +0 −7, p=0.016 |
| only no-placeholder | 45/68, 66.2% [54.3, 76.3] | +0 −0, p=1 | +0 −7, p=0.016 |
| only not-one-app | 45/68, 66.2% [54.3, 76.3] | +0 −0, p=1 | +0 −7, p=0.016 |

## static called static

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 34/36, 94.4% [81.9, 98.5] | +0 −0, p=1 | +0 −2, p=0.5 |
| all rules | 36/36, 100.0% [90.4, 100.0] | +2 −0, p=0.5 | +0 −0, p=1 |
| all but imports | 36/36, 100.0% [90.4, 100.0] | +2 −0, p=0.5 | +0 −0, p=1 |
| all but django | 36/36, 100.0% [90.4, 100.0] | +2 −0, p=0.5 | +0 −0, p=1 |
| all but gradio | 36/36, 100.0% [90.4, 100.0] | +2 −0, p=0.5 | +0 −0, p=1 |
| all but subfolders | 34/36, 94.4% [81.9, 98.5] | +0 −0, p=1 | +0 −2, p=0.5 |
| all but hidden-python | 36/36, 100.0% [90.4, 100.0] | +2 −0, p=0.5 | +0 −0, p=1 |
| all but npm-dev | 36/36, 100.0% [90.4, 100.0] | +2 −0, p=0.5 | +0 −0, p=1 |
| all but node-entry | 36/36, 100.0% [90.4, 100.0] | +2 −0, p=0.5 | +0 −0, p=1 |
| all but requires-python | 36/36, 100.0% [90.4, 100.0] | +2 −0, p=0.5 | +0 −0, p=1 |
| all but no-placeholder | 36/36, 100.0% [90.4, 100.0] | +2 −0, p=0.5 | +0 −0, p=1 |
| all but not-one-app | 36/36, 100.0% [90.4, 100.0] | +2 −0, p=0.5 | +0 −0, p=1 |
| only imports | 34/36, 94.4% [81.9, 98.5] | +0 −0, p=1 | +0 −2, p=0.5 |
| only django | 34/36, 94.4% [81.9, 98.5] | +0 −0, p=1 | +0 −2, p=0.5 |
| only gradio | 34/36, 94.4% [81.9, 98.5] | +0 −0, p=1 | +0 −2, p=0.5 |
| only subfolders | 36/36, 100.0% [90.4, 100.0] | +2 −0, p=0.5 | +0 −0, p=1 |
| only hidden-python | 34/36, 94.4% [81.9, 98.5] | +0 −0, p=1 | +0 −2, p=0.5 |
| only npm-dev | 34/36, 94.4% [81.9, 98.5] | +0 −0, p=1 | +0 −2, p=0.5 |
| only node-entry | 34/36, 94.4% [81.9, 98.5] | +0 −0, p=1 | +0 −2, p=0.5 |
| only requires-python | 34/36, 94.4% [81.9, 98.5] | +0 −0, p=1 | +0 −2, p=0.5 |
| only no-placeholder | 34/36, 94.4% [81.9, 98.5] | +0 −0, p=1 | +0 −2, p=0.5 |
| only not-one-app | 34/36, 94.4% [81.9, 98.5] | +0 −0, p=1 | +0 −2, p=0.5 |

## target exists

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 122/282, 43.3% [37.6, 49.1] | +0 −0, p=1 | +0 −143, p=1.8e-43 |
| all rules | 265/282, 94.0% [90.6, 96.2] | +143 −0, p=1.8e-43 | +0 −0, p=1 |
| all but imports | 195/282, 69.1% [63.5, 74.3] | +74 −1, p=4e-21 | +0 −70, p=1.7e-21 |
| all but django | 247/282, 87.6% [83.2, 90.9] | +125 −0, p=4.7e-38 | +0 −18, p=7.6e-06 |
| all but gradio | 240/282, 85.1% [80.5, 88.8] | +118 −0, p=6e-36 | +0 −25, p=6e-08 |
| all but subfolders | 203/282, 72.0% [66.5, 76.9] | +82 −1, p=1.7e-23 | +0 −62, p=4.3e-19 |
| all but hidden-python | 262/282, 92.9% [89.3, 95.4] | +140 −0, p=1.4e-42 | +0 −3, p=0.25 |
| all but npm-dev | 250/282, 88.7% [84.4, 91.8] | +128 −0, p=5.9e-39 | +0 −15, p=6.1e-05 |
| all but node-entry | 261/282, 92.6% [88.9, 95.1] | +140 −1, p=1e-40 | +0 −4, p=0.12 |
| all but requires-python | 265/282, 94.0% [90.6, 96.2] | +143 −0, p=1.8e-43 | +0 −0, p=1 |
| all but no-placeholder | 265/282, 94.0% [90.6, 96.2] | +143 −0, p=1.8e-43 | +0 −0, p=1 |
| all but not-one-app | 265/282, 94.0% [90.6, 96.2] | +143 −0, p=1.8e-43 | +0 −0, p=1 |
| only imports | 155/282, 55.0% [49.1, 60.7] | +33 −0, p=2.3e-10 | +0 −110, p=1.5e-33 |
| only django | 137/282, 48.6% [42.8, 54.4] | +15 −0, p=6.1e-05 | +0 −128, p=5.9e-39 |
| only gradio | 133/282, 47.2% [41.4, 53.0] | +11 −0, p=0.00098 | +0 −132, p=3.7e-40 |
| only subfolders | 150/282, 53.2% [47.4, 58.9] | +29 −1, p=5.8e-08 | +0 −115, p=4.8e-35 |
| only hidden-python | 122/282, 43.3% [37.6, 49.1] | +0 −0, p=1 | +0 −143, p=1.8e-43 |
| only npm-dev | 135/282, 47.9% [42.1, 53.7] | +13 −0, p=0.00024 | +0 −130, p=1.5e-39 |
| only node-entry | 124/282, 44.0% [38.3, 49.8] | +2 −0, p=0.5 | +0 −141, p=7.2e-43 |
| only requires-python | 122/282, 43.3% [37.6, 49.1] | +0 −0, p=1 | +0 −143, p=1.8e-43 |
| only no-placeholder | 121/282, 42.9% [37.3, 48.7] | +0 −1, p=1 | +0 −144, p=9e-44 |
| only not-one-app | 122/282, 43.3% [37.6, 49.1] | +0 −0, p=1 | +0 −143, p=1.8e-43 |

## target is missing

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 127/282, 45.0% [39.3, 50.9] | +0 −0, p=1 | +127 −0, p=1.2e-38 |
| all rules | 0/282, 0.0% [0.0, 1.3] | +0 −127, p=1.2e-38 | +0 −0, p=1 |
| all but imports | 0/282, 0.0% [0.0, 1.3] | +0 −127, p=1.2e-38 | +0 −0, p=1 |
| all but django | 0/282, 0.0% [0.0, 1.3] | +0 −127, p=1.2e-38 | +0 −0, p=1 |
| all but gradio | 0/282, 0.0% [0.0, 1.3] | +0 −127, p=1.2e-38 | +0 −0, p=1 |
| all but subfolders | 0/282, 0.0% [0.0, 1.3] | +0 −127, p=1.2e-38 | +0 −0, p=1 |
| all but hidden-python | 0/282, 0.0% [0.0, 1.3] | +0 −127, p=1.2e-38 | +0 −0, p=1 |
| all but npm-dev | 7/282, 2.5% [1.2, 5.0] | +1 −121, p=4.6e-35 | +7 −0, p=0.016 |
| all but node-entry | 0/282, 0.0% [0.0, 1.3] | +0 −127, p=1.2e-38 | +0 −0, p=1 |
| all but requires-python | 0/282, 0.0% [0.0, 1.3] | +0 −127, p=1.2e-38 | +0 −0, p=1 |
| all but no-placeholder | 14/282, 5.0% [3.0, 8.2] | +1 −114, p=5.6e-33 | +14 −0, p=0.00012 |
| all but not-one-app | 0/282, 0.0% [0.0, 1.3] | +0 −127, p=1.2e-38 | +0 −0, p=1 |
| only imports | 98/282, 34.8% [29.4, 40.5] | +0 −29, p=3.7e-09 | +98 −0, p=6.3e-30 |
| only django | 112/282, 39.7% [34.2, 45.5] | +0 −15, p=6.1e-05 | +112 −0, p=3.9e-34 |
| only gradio | 116/282, 41.1% [35.5, 47.0] | +0 −11, p=0.00098 | +116 −0, p=2.4e-35 |
| only subfolders | 122/282, 43.3% [37.6, 49.1] | +6 −11, p=0.33 | +122 −0, p=3.8e-37 |
| only hidden-python | 127/282, 45.0% [39.3, 50.9] | +0 −0, p=1 | +127 −0, p=1.2e-38 |
| only npm-dev | 114/282, 40.4% [34.9, 46.2] | +0 −13, p=0.00024 | +114 −0, p=9.6e-35 |
| only node-entry | 125/282, 44.3% [38.6, 50.2] | +0 −2, p=0.5 | +125 −0, p=4.7e-38 |
| only requires-python | 127/282, 45.0% [39.3, 50.9] | +0 −0, p=1 | +127 −0, p=1.2e-38 |
| only no-placeholder | 6/282, 2.1% [1.0, 4.6] | +0 −121, p=7.5e-37 | +6 −0, p=0.031 |
| only not-one-app | 127/282, 45.0% [39.3, 50.9] | +0 −0, p=1 | +127 −0, p=1.2e-38 |

## library: flagged

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 0/29, 0.0% [0.0, 11.7] | +0 −0, p=1 | +0 −20, p=1.9e-06 |
| all rules | 20/29, 69.0% [50.8, 82.7] | +20 −0, p=1.9e-06 | +0 −0, p=1 |
| all but imports | 18/29, 62.1% [44.0, 77.3] | +18 −0, p=7.6e-06 | +0 −2, p=0.5 |
| all but django | 21/29, 72.4% [54.3, 85.3] | +21 −0, p=9.5e-07 | +2 −1, p=1 |
| all but gradio | 22/29, 75.9% [57.9, 87.8] | +22 −0, p=4.8e-07 | +2 −0, p=0.5 |
| all but subfolders | 19/29, 65.5% [47.3, 80.1] | +19 −0, p=3.8e-06 | +0 −1, p=1 |
| all but hidden-python | 19/29, 65.5% [47.3, 80.1] | +19 −0, p=3.8e-06 | +0 −1, p=1 |
| all but npm-dev | 20/29, 69.0% [50.8, 82.7] | +20 −0, p=1.9e-06 | +0 −0, p=1 |
| all but node-entry | 20/29, 69.0% [50.8, 82.7] | +20 −0, p=1.9e-06 | +0 −0, p=1 |
| all but requires-python | 20/29, 69.0% [50.8, 82.7] | +20 −0, p=1.9e-06 | +0 −0, p=1 |
| all but no-placeholder | 20/29, 69.0% [50.8, 82.7] | +20 −0, p=1.9e-06 | +0 −0, p=1 |
| all but not-one-app | 0/29, 0.0% [0.0, 11.7] | +0 −0, p=1 | +0 −20, p=1.9e-06 |
| only imports | 0/29, 0.0% [0.0, 11.7] | +0 −0, p=1 | +0 −20, p=1.9e-06 |
| only django | 0/29, 0.0% [0.0, 11.7] | +0 −0, p=1 | +0 −20, p=1.9e-06 |
| only gradio | 0/29, 0.0% [0.0, 11.7] | +0 −0, p=1 | +0 −20, p=1.9e-06 |
| only subfolders | 0/29, 0.0% [0.0, 11.7] | +0 −0, p=1 | +0 −20, p=1.9e-06 |
| only hidden-python | 0/29, 0.0% [0.0, 11.7] | +0 −0, p=1 | +0 −20, p=1.9e-06 |
| only npm-dev | 0/29, 0.0% [0.0, 11.7] | +0 −0, p=1 | +0 −20, p=1.9e-06 |
| only node-entry | 0/29, 0.0% [0.0, 11.7] | +0 −0, p=1 | +0 −20, p=1.9e-06 |
| only requires-python | 0/29, 0.0% [0.0, 11.7] | +0 −0, p=1 | +0 −20, p=1.9e-06 |
| only no-placeholder | 0/29, 0.0% [0.0, 11.7] | +0 −0, p=1 | +0 −20, p=1.9e-06 |
| only not-one-app | 23/29, 79.3% [61.6, 90.2] | +23 −0, p=2.4e-07 | +4 −1, p=0.38 |

## library: flagged, of the rest

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 0/253, 0.0% [0.0, 1.5] | +0 −0, p=1 | +0 −8, p=0.0078 |
| all rules | 8/253, 3.2% [1.6, 6.1] | +8 −0, p=0.0078 | +0 −0, p=1 |
| all but imports | 6/253, 2.4% [1.1, 5.1] | +6 −0, p=0.031 | +0 −2, p=0.5 |
| all but django | 10/253, 4.0% [2.2, 7.1] | +10 −0, p=0.002 | +2 −0, p=0.5 |
| all but gradio | 13/253, 5.1% [3.0, 8.6] | +13 −0, p=0.00024 | +5 −0, p=0.062 |
| all but subfolders | 21/253, 8.3% [5.5, 12.4] | +21 −0, p=9.5e-07 | +13 −0, p=0.00024 |
| all but hidden-python | 6/253, 2.4% [1.1, 5.1] | +6 −0, p=0.031 | +0 −2, p=0.5 |
| all but npm-dev | 8/253, 3.2% [1.6, 6.1] | +8 −0, p=0.0078 | +0 −0, p=1 |
| all but node-entry | 8/253, 3.2% [1.6, 6.1] | +8 −0, p=0.0078 | +0 −0, p=1 |
| all but requires-python | 8/253, 3.2% [1.6, 6.1] | +8 −0, p=0.0078 | +0 −0, p=1 |
| all but no-placeholder | 8/253, 3.2% [1.6, 6.1] | +8 −0, p=0.0078 | +0 −0, p=1 |
| all but not-one-app | 0/253, 0.0% [0.0, 1.5] | +0 −0, p=1 | +0 −8, p=0.0078 |
| only imports | 0/253, 0.0% [0.0, 1.5] | +0 −0, p=1 | +0 −8, p=0.0078 |
| only django | 0/253, 0.0% [0.0, 1.5] | +0 −0, p=1 | +0 −8, p=0.0078 |
| only gradio | 0/253, 0.0% [0.0, 1.5] | +0 −0, p=1 | +0 −8, p=0.0078 |
| only subfolders | 0/253, 0.0% [0.0, 1.5] | +0 −0, p=1 | +0 −8, p=0.0078 |
| only hidden-python | 0/253, 0.0% [0.0, 1.5] | +0 −0, p=1 | +0 −8, p=0.0078 |
| only npm-dev | 0/253, 0.0% [0.0, 1.5] | +0 −0, p=1 | +0 −8, p=0.0078 |
| only node-entry | 0/253, 0.0% [0.0, 1.5] | +0 −0, p=1 | +0 −8, p=0.0078 |
| only requires-python | 0/253, 0.0% [0.0, 1.5] | +0 −0, p=1 | +0 −8, p=0.0078 |
| only no-placeholder | 0/253, 0.0% [0.0, 1.5] | +0 −0, p=1 | +0 −8, p=0.0078 |
| only not-one-app | 24/253, 9.5% [6.5, 13.7] | +24 −0, p=1.2e-07 | +16 −0, p=3.1e-05 |

## several services: flagged

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 0/28, 0.0% [0.0, 12.1] | +0 −0, p=1 | +0 −20, p=1.9e-06 |
| all rules | 20/28, 71.4% [52.9, 84.7] | +20 −0, p=1.9e-06 | +0 −0, p=1 |
| all but imports | 20/28, 71.4% [52.9, 84.7] | +20 −0, p=1.9e-06 | +0 −0, p=1 |
| all but django | 19/28, 67.9% [49.3, 82.1] | +19 −0, p=3.8e-06 | +0 −1, p=1 |
| all but gradio | 19/28, 67.9% [49.3, 82.1] | +19 −0, p=3.8e-06 | +0 −1, p=1 |
| all but subfolders | 12/28, 42.9% [26.5, 60.9] | +12 −0, p=0.00049 | +0 −8, p=0.0078 |
| all but hidden-python | 20/28, 71.4% [52.9, 84.7] | +20 −0, p=1.9e-06 | +0 −0, p=1 |
| all but npm-dev | 20/28, 71.4% [52.9, 84.7] | +20 −0, p=1.9e-06 | +0 −0, p=1 |
| all but node-entry | 20/28, 71.4% [52.9, 84.7] | +20 −0, p=1.9e-06 | +0 −0, p=1 |
| all but requires-python | 20/28, 71.4% [52.9, 84.7] | +20 −0, p=1.9e-06 | +0 −0, p=1 |
| all but no-placeholder | 20/28, 71.4% [52.9, 84.7] | +20 −0, p=1.9e-06 | +0 −0, p=1 |
| all but not-one-app | 0/28, 0.0% [0.0, 12.1] | +0 −0, p=1 | +0 −20, p=1.9e-06 |
| only imports | 0/28, 0.0% [0.0, 12.1] | +0 −0, p=1 | +0 −20, p=1.9e-06 |
| only django | 0/28, 0.0% [0.0, 12.1] | +0 −0, p=1 | +0 −20, p=1.9e-06 |
| only gradio | 0/28, 0.0% [0.0, 12.1] | +0 −0, p=1 | +0 −20, p=1.9e-06 |
| only subfolders | 0/28, 0.0% [0.0, 12.1] | +0 −0, p=1 | +0 −20, p=1.9e-06 |
| only hidden-python | 0/28, 0.0% [0.0, 12.1] | +0 −0, p=1 | +0 −20, p=1.9e-06 |
| only npm-dev | 0/28, 0.0% [0.0, 12.1] | +0 −0, p=1 | +0 −20, p=1.9e-06 |
| only node-entry | 0/28, 0.0% [0.0, 12.1] | +0 −0, p=1 | +0 −20, p=1.9e-06 |
| only requires-python | 0/28, 0.0% [0.0, 12.1] | +0 −0, p=1 | +0 −20, p=1.9e-06 |
| only no-placeholder | 0/28, 0.0% [0.0, 12.1] | +0 −0, p=1 | +0 −20, p=1.9e-06 |
| only not-one-app | 11/28, 39.3% [23.6, 57.6] | +11 −0, p=0.00098 | +0 −9, p=0.0039 |

## several services: flagged, of the rest

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 0/254, 0.0% [0.0, 1.5] | +0 −0, p=1 | +0 −21, p=9.5e-07 |
| all rules | 21/254, 8.3% [5.5, 12.3] | +21 −0, p=9.5e-07 | +0 −0, p=1 |
| all but imports | 22/254, 8.7% [5.8, 12.8] | +22 −0, p=4.8e-07 | +1 −0, p=1 |
| all but django | 20/254, 7.9% [5.2, 11.8] | +20 −0, p=1.9e-06 | +0 −1, p=1 |
| all but gradio | 19/254, 7.5% [4.8, 11.4] | +19 −0, p=3.8e-06 | +0 −2, p=0.5 |
| all but subfolders | 18/254, 7.1% [4.5, 10.9] | +18 −0, p=7.6e-06 | +0 −3, p=0.25 |
| all but hidden-python | 22/254, 8.7% [5.8, 12.8] | +22 −0, p=4.8e-07 | +1 −0, p=1 |
| all but npm-dev | 21/254, 8.3% [5.5, 12.3] | +21 −0, p=9.5e-07 | +0 −0, p=1 |
| all but node-entry | 21/254, 8.3% [5.5, 12.3] | +21 −0, p=9.5e-07 | +0 −0, p=1 |
| all but requires-python | 21/254, 8.3% [5.5, 12.3] | +21 −0, p=9.5e-07 | +0 −0, p=1 |
| all but no-placeholder | 21/254, 8.3% [5.5, 12.3] | +21 −0, p=9.5e-07 | +0 −0, p=1 |
| all but not-one-app | 0/254, 0.0% [0.0, 1.5] | +0 −0, p=1 | +0 −21, p=9.5e-07 |
| only imports | 0/254, 0.0% [0.0, 1.5] | +0 −0, p=1 | +0 −21, p=9.5e-07 |
| only django | 0/254, 0.0% [0.0, 1.5] | +0 −0, p=1 | +0 −21, p=9.5e-07 |
| only gradio | 0/254, 0.0% [0.0, 1.5] | +0 −0, p=1 | +0 −21, p=9.5e-07 |
| only subfolders | 0/254, 0.0% [0.0, 1.5] | +0 −0, p=1 | +0 −21, p=9.5e-07 |
| only hidden-python | 0/254, 0.0% [0.0, 1.5] | +0 −0, p=1 | +0 −21, p=9.5e-07 |
| only npm-dev | 0/254, 0.0% [0.0, 1.5] | +0 −0, p=1 | +0 −21, p=9.5e-07 |
| only node-entry | 0/254, 0.0% [0.0, 1.5] | +0 −0, p=1 | +0 −21, p=9.5e-07 |
| only requires-python | 0/254, 0.0% [0.0, 1.5] | +0 −0, p=1 | +0 −21, p=9.5e-07 |
| only no-placeholder | 0/254, 0.0% [0.0, 1.5] | +0 −0, p=1 | +0 −21, p=9.5e-07 |
| only not-one-app | 17/254, 6.7% [4.2, 10.5] | +17 −0, p=1.5e-05 | +0 −4, p=0.12 |

## entry file, where not flagged

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 24/57, 42.1% [30.2, 55.0] |  |  |
| all rules | 66/81, 81.5% [71.7, 88.4] |  |  |
| all but imports | 43/50, 86.0% [73.8, 93.0] |  |  |
| all but django | 56/72, 77.8% [66.9, 85.8] |  |  |
| all but gradio | 55/70, 78.6% [67.6, 86.6] |  |  |
| all but subfolders | 59/69, 85.5% [75.3, 91.9] |  |  |
| all but hidden-python | 64/79, 81.0% [71.0, 88.1] |  |  |
| all but npm-dev | 66/81, 81.5% [71.7, 88.4] |  |  |
| all but node-entry | 64/79, 81.0% [71.0, 88.1] |  |  |
| all but requires-python | 66/81, 81.5% [71.7, 88.4] |  |  |
| all but no-placeholder | 66/81, 81.5% [71.7, 88.4] |  |  |
| all but not-one-app | 80/101, 79.2% [70.3, 86.0] |  |  |
| only imports | 41/64, 64.1% [51.8, 74.7] |  |  |
| only django | 35/68, 51.5% [39.8, 62.9] |  |  |
| only gradio | 32/71, 45.1% [34.0, 56.6] |  |  |
| only subfolders | 24/63, 38.1% [27.1, 50.4] |  |  |
| only hidden-python | 24/57, 42.1% [30.2, 55.0] |  |  |
| only npm-dev | 24/57, 42.1% [30.2, 55.0] |  |  |
| only node-entry | 26/59, 44.1% [32.2, 56.7] |  |  |
| only requires-python | 24/57, 42.1% [30.2, 55.0] |  |  |
| only no-placeholder | 24/31, 77.4% [60.2, 88.6] |  |  |
| only not-one-app | 23/45, 51.1% [37.0, 65.0] |  |  |

## gave up

| Rules | Rate | Against before | Against all rules |
|---|---|---|---|
| before (no new rules) | 35/318, 11.0% [8.0, 14.9] | +0 −0, p=1 | +31 −13, p=0.0096 |
| all rules | 17/318, 5.3% [3.4, 8.4] | +13 −31, p=0.0096 | +0 −0, p=1 |
| all but imports | 87/318, 27.4% [22.8, 32.5] | +75 −23, p=1.3e-07 | +70 −0, p=1.7e-21 |
| all but django | 35/318, 11.0% [8.0, 14.9] | +30 −30, p=1 | +18 −0, p=7.6e-06 |
| all but gradio | 42/318, 13.2% [9.9, 17.4] | +36 −29, p=0.46 | +25 −0, p=6e-08 |
| all but subfolders | 81/318, 25.5% [21.0, 30.5] | +52 −6, p=3.2e-10 | +64 −0, p=1.1e-19 |
| all but hidden-python | 20/318, 6.3% [4.1, 9.5] | +16 −31, p=0.04 | +3 −0, p=0.25 |
| all but npm-dev | 25/318, 7.9% [5.4, 11.3] | +20 −30, p=0.2 | +8 −0, p=0.0078 |
| all but node-entry | 21/318, 6.6% [4.4, 9.9] | +16 −30, p=0.054 | +4 −0, p=0.12 |
| all but requires-python | 17/318, 5.3% [3.4, 8.4] | +13 −31, p=0.0096 | +0 −0, p=1 |
| all but no-placeholder | 3/318, 0.9% [0.3, 2.7] | +0 −32, p=4.7e-10 | +0 −14, p=0.00012 |
| all but not-one-app | 17/318, 5.3% [3.4, 8.4] | +13 −31, p=0.0096 | +0 −0, p=1 |
| only imports | 31/318, 9.7% [7.0, 13.5] | +0 −4, p=0.12 | +27 −13, p=0.038 |
| only django | 35/318, 11.0% [8.0, 14.9] | +0 −0, p=1 | +31 −13, p=0.0096 |
| only gradio | 35/318, 11.0% [8.0, 14.9] | +0 −0, p=1 | +31 −13, p=0.0096 |
| only subfolders | 10/318, 3.1% [1.7, 5.7] | +0 −25, p=6e-08 | +7 −14, p=0.19 |
| only hidden-python | 35/318, 11.0% [8.0, 14.9] | +0 −0, p=1 | +31 −13, p=0.0096 |
| only npm-dev | 35/318, 11.0% [8.0, 14.9] | +0 −0, p=1 | +31 −13, p=0.0096 |
| only node-entry | 35/318, 11.0% [8.0, 14.9] | +0 −0, p=1 | +31 −13, p=0.0096 |
| only requires-python | 35/318, 11.0% [8.0, 14.9] | +0 −0, p=1 | +31 −13, p=0.0096 |
| only no-placeholder | 157/318, 49.4% [43.9, 54.8] | +122 −0, p=3.8e-37 | +140 −0, p=1.4e-42 |
| only not-one-app | 35/318, 11.0% [8.0, 14.9] | +0 −0, p=1 | +31 −13, p=0.0096 |

## Version files, across sources

Scored only where a Dockerfile also gives a version, in the full tree. *Without* is all rules but this one.

| Reads | Scored on | Repos | Without | With | Paired |
|---|---|---:|---:|---:|---|
| version files | Dockerfile | 8 | 5 | 6 | +2 −1, p=1 |

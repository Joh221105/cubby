# Python entry files: fixed rules, train and dev

In-sample, entry file only, direct labels, framework given. "Listed" is how often the label is a Python file the scan lists at all.

| Split | Framework | Labeled | Shallowest importing file | Ranking rule | Listed |
|---|---|---:|---:|---:|---:|
| train | streamlit | 19 | 14 | 13 | 19 |
| train | gradio | 19 | 13 | 15 | 19 |
| train | fastapi | 26 | 14 | 21 | 26 |
| train | flask | 22 | 15 | 15 | 22 |
| train | django | 13 | 13 | 13 | 13 |
| **train** | **all** | 99 | 69 | 77 | 99 |
| dev | streamlit | 10 | 9 | 9 | 10 |
| dev | gradio | 5 | 1 | 1 | 5 |
| dev | fastapi | 11 | 8 | 9 | 11 |
| dev | flask | 10 | 6 | 7 | 10 |
| dev | django | 4 | 4 | 4 | 4 |
| **dev** | **all** | 40 | 28 | 30 | 40 |

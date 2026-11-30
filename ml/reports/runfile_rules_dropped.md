# Run-file rules, which were dropped

From commit bc2f402, the last with these rules: `cubby-eval -cross` on each split. "Asked only when" is the variant that looks at run files only after the code gave no answer. The version-file row here is an earlier version of that rule, for Python only; rules_*.md has the one kept.

## train

One rule reads one kind of file in the full tree, and is scored only where another kind also gives a direct answer. *Without* is all rules but the run-file ones, on the same tree. The same people wrote both files, so this says the files agree and the rule reads its own correctly, not that either is right.

| Reads | Scored on | Field | Repos | Rule had an answer | Without | With | Paired |
|---|---|---|---:|---:|---:|---:|---|
| dockerfile | procfile | entrypoint | 2 | 2 | 2 | 2 | +0 −0, p=1 |
| dockerfile | procfile | command | 2 | 2 | 1 | 1 | +0 −0, p=1 |
| dockerfile | readme | entrypoint | 28 | 24 | 18 | 18 | +1 −1, p=1 |
| dockerfile | readme | command | 28 | 24 | 15 | 15 | +1 −1, p=1 |
| procfile | dockerfile | entrypoint | 2 | 2 | 2 | 2 | +0 −0, p=1 |
| procfile | dockerfile | command | 2 | 2 | 1 | 1 | +0 −0, p=1 |
| procfile | readme | entrypoint | 7 | 7 | 7 | 5 | +0 −2, p=0.5 |
| procfile | readme | command | 7 | 7 | 1 | 1 | +0 −0, p=1 |
| readme | dockerfile | entrypoint | 28 | 19 | 19 | 18 | +1 −2, p=1 |
| readme | dockerfile | command | 28 | 19 | 15 | 14 | +1 −2, p=1 |
| readme | procfile | entrypoint | 7 | 6 | 5 | 5 | +0 −0, p=1 |
| readme | procfile | command | 7 | 6 | 1 | 1 | +0 −0, p=1 |
| version files | dockerfile | runtime version | 8 | 8 | 5 | 7 | +2 −0, p=0.5 |

Asked only when the code gives no answer (17 repos), run files give one for 2, 1 of them without a command label.

## dev

One rule reads one kind of file in the full tree, and is scored only where another kind also gives a direct answer. *Without* is all rules but the run-file ones, on the same tree. The same people wrote both files, so this says the files agree and the rule reads its own correctly, not that either is right.

| Reads | Scored on | Field | Repos | Rule had an answer | Without | With | Paired |
|---|---|---|---:|---:|---:|---:|---|
| dockerfile | procfile | entrypoint | 0 | 0 | 0 | 0 | +0 −0, p=1 |
| dockerfile | procfile | command | 0 | 0 | 0 | 0 | +0 −0, p=1 |
| dockerfile | readme | entrypoint | 11 | 10 | 5 | 5 | +1 −1, p=1 |
| dockerfile | readme | command | 11 | 10 | 4 | 4 | +0 −0, p=1 |
| procfile | dockerfile | entrypoint | 0 | 0 | 0 | 0 | +0 −0, p=1 |
| procfile | dockerfile | command | 0 | 0 | 0 | 0 | +0 −0, p=1 |
| procfile | readme | entrypoint | 1 | 1 | 1 | 1 | +0 −0, p=1 |
| procfile | readme | command | 1 | 1 | 0 | 0 | +0 −0, p=1 |
| readme | dockerfile | entrypoint | 11 | 7 | 7 | 7 | +1 −1, p=1 |
| readme | dockerfile | command | 11 | 7 | 6 | 5 | +0 −1, p=1 |
| readme | procfile | entrypoint | 1 | 0 | 1 | 1 | +0 −0, p=1 |
| readme | procfile | command | 1 | 0 | 0 | 0 | +0 −0, p=1 |
| version files | dockerfile | runtime version | 7 | 7 | 4 | 5 | +1 −0, p=1 |

Asked only when the code gives no answer (4 repos), run files give one for 0, 0 of them without a command label.

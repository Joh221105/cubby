# Gold sample: review sheet

**Not human-verified.** 52 repos, originally 54 (6 per framework) drawn with a fixed seed from v1's dev and test splits; two were removed with the spam. Two are in train after v2's splits were recut.

What the artifacts show, and no more:

- The answers are one fast pass by one model. `gold.jsonl`, the script that generated it, and `agreement.json` were written in the same second, under a minute after the repo excerpts were printed. There was no second look, and no reading of whole repos can be shown.
- The excerpts left out the weak labels, but nothing shows how the answers were influenced by anything else, so no claim of blindness is made. They were made from the same files as the weak labels (Dockerfile lines, README commands), by the same model that wrote the labeler. Agreement between them is optimistic.
- The labeler was changed after its disagreements with these answers were seen, on dev and test repos. After the changes agreement on v1's dev repos was 99 of 99, which is what fitting to the answers looks like. Later, v2 labeler changes were driven by a review, not these answers, but the answers were known.

So neither set of numbers is an independent estimate of label quality. `agreement_v1.json` is the only one computed before any of those changes:

| Field | v1, before the changes | v2, after (contaminated) |
|---|---:|---:|
| runtime_kind | 40 / 40 | 39 / 39 |
| launch_type | 36 / 36 | 36 / 36 |
| launcher | 33 / 36 | 36 / 37 |
| entrypoint | 30 / 34 | 33 / 36 |
| port_handling | 22 / 22 | 22 / 22 |
| runtime_version | 15 / 17 | 15 / 17 |

Judged pairs leave out leaky labels, blanks, and 8 repos the model answered as not being one launchable app (libraries, service collections, a framework). Four of those still carry a label.

## How to verify

1. Open `review.csv`: one row per repo and field, all columns filled except `human_verdict` and `human_value`. Start with `verdict` = `disagree` and `not an app`, then `label missing`, then a random 30 of `agree`.
2. Open the `url`, which is pinned to the commit. **Read only; don't run or install anything.**
3. Write `human_verdict` (`label right`, `model right`, `both wrong`, `unclear`) and `human_value` when neither is right.
4. Don't edit the labels in `data/`: corrections belong in a new dataset version.

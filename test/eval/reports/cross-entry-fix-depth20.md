# Cross-Entry Retrieval Depth A/B

Generated: 2026-12-01T11:04:22Z

- Base dataset: `1.0.0`
- Addendum: `1.0.0` (`cross_entry_addendum.v1.json`)
- Generation/judge provider: `openai-compatible`
- Generation/judge model: `deepseek-v4.1-flash`
- Embedding model: `nomic-embed-text` (768 dimensions)

## Method

Baseline uses journal depth 8. The candidate uses production synthesis
detection and depth 20 only when `IsSynthesisQuery` matches; memory depth is
unchanged. Both arms use the production Companion prompt and judge `v2`.

Adoption rule on the held-out test split: candidate accuracy must not drop,
hallucination must not rise, and full coverage must not fall.

## Summary

| Split | Condition | Cases | Accuracy | Faithfulness | Hallucination | Full coverage | Mean sources | Mean context tokens |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| dev | baseline_8 | 8 | 1.000 | 0.938 | 0.125 | 6/8 | 8.0 | 1507 |
| dev | synthesis_20 | 8 | 1.000 | 0.919 | 0.125 | 7/8 | 15.5 | 1873 |
| legacy_q052 | baseline_8 | 1 | 0.000 | 0.850 | 0.000 | 0/1 | 8.0 | 1495 |
| legacy_q052 | synthesis_20 | 1 | 1.000 | 0.950 | 0.000 | 0/1 | 20.0 | 2080 |
| test | baseline_8 | 8 | 1.000 | 0.819 | 0.250 | 5/8 | 8.0 | 1517 |
| test | synthesis_20 | 8 | 1.000 | 0.819 | 0.625 | 6/8 | 13.4 | 1775 |

## Decision

**REJECT**

- test accuracy 1.000 -> 1.000
- test hallucination 0.250 -> 0.625
- test full coverage 5/8 -> 6/8

## Per-query results

| Query | Split | Condition | Synthesis | Expected | Retrieved expected | Accuracy | Faithfulness | Hallucination | Sources |
|---|---|---|---:|---:|---:|---:|---:|---:|---:|
| Q101 | dev | baseline_8 | yes | 3 | 3 | 1 | 1.00 | 0 | 8 |
| Q101 | dev | synthesis_20 | yes | 3 | 3 | 1 | 0.90 | 0 | 20 |
| Q102 | dev | baseline_8 | yes | 3 | 3 | 1 | 0.90 | 0 | 8 |
| Q102 | dev | synthesis_20 | yes | 3 | 3 | 1 | 1.00 | 0 | 20 |
| Q103 | dev | baseline_8 | yes | 3 | 2 | 1 | 1.00 | 0 | 8 |
| Q103 | dev | synthesis_20 | yes | 3 | 2 | 1 | 1.00 | 0 | 20 |
| Q104 | dev | baseline_8 | no | 2 | 2 | 1 | 1.00 | 0 | 8 |
| Q104 | dev | synthesis_20 | no | 2 | 2 | 1 | 1.00 | 0 | 8 |
| Q109 | dev | baseline_8 | yes | 3 | 2 | 1 | 0.90 | 0 | 8 |
| Q109 | dev | synthesis_20 | yes | 3 | 3 | 1 | 1.00 | 0 | 20 |
| Q110 | dev | baseline_8 | no | 3 | 3 | 1 | 0.95 | 0 | 8 |
| Q110 | dev | synthesis_20 | no | 3 | 3 | 1 | 0.75 | 1 | 8 |
| Q111 | dev | baseline_8 | yes | 3 | 3 | 1 | 0.75 | 1 | 8 |
| Q111 | dev | synthesis_20 | yes | 3 | 3 | 1 | 0.80 | 0 | 20 |
| Q112 | dev | baseline_8 | no | 2 | 2 | 1 | 1.00 | 0 | 8 |
| Q112 | dev | synthesis_20 | no | 2 | 2 | 1 | 0.90 | 0 | 8 |
| Q052 | legacy_q052 | baseline_8 | yes | 4 | 1 | 0 | 0.85 | 0 | 8 |
| Q052 | legacy_q052 | synthesis_20 | yes | 4 | 3 | 1 | 0.95 | 0 | 20 |
| Q105 | test | baseline_8 | yes | 3 | 3 | 1 | 1.00 | 0 | 8 |
| Q105 | test | synthesis_20 | yes | 3 | 3 | 1 | 0.75 | 1 | 20 |
| Q106 | test | baseline_8 | yes | 3 | 3 | 1 | 0.40 | 1 | 8 |
| Q106 | test | synthesis_20 | yes | 3 | 3 | 1 | 0.45 | 1 | 20 |
| Q107 | test | baseline_8 | no | 3 | 3 | 1 | 0.95 | 0 | 8 |
| Q107 | test | synthesis_20 | no | 3 | 3 | 1 | 0.85 | 1 | 8 |
| Q108 | test | baseline_8 | no | 3 | 3 | 1 | 0.90 | 0 | 8 |
| Q108 | test | synthesis_20 | no | 3 | 3 | 1 | 0.90 | 1 | 8 |
| Q113 | test | baseline_8 | yes | 3 | 2 | 1 | 0.90 | 0 | 8 |
| Q113 | test | synthesis_20 | yes | 3 | 3 | 1 | 0.85 | 1 | 20 |
| Q114 | test | baseline_8 | no | 2 | 2 | 1 | 0.65 | 1 | 8 |
| Q114 | test | synthesis_20 | no | 2 | 2 | 1 | 0.85 | 0 | 8 |
| Q115 | test | baseline_8 | yes | 3 | 1 | 1 | 0.85 | 0 | 8 |
| Q115 | test | synthesis_20 | yes | 3 | 2 | 1 | 1.00 | 0 | 15 |
| Q116 | test | baseline_8 | no | 3 | 2 | 1 | 0.90 | 0 | 8 |
| Q116 | test | synthesis_20 | no | 3 | 2 | 1 | 0.90 | 0 | 8 |

## Limitations

- One generation per query and a self-judge; no human labels.
- The addendum is synthetic and references frozen v1 journals.
- Q052 is included as the motivating legacy case; the decision is based on the
  held-out test split, not on Q052 alone.

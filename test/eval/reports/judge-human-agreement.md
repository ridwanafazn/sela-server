# Judge-Human Agreement

Status: **PENDING HUMAN REVIEW**.
Judge rubric: **v2**.

The 15-case sample is in `generation-review-sample.md`.
Use `generation-review-blind.csv` for reviewer labels; it omits the judge
scores to avoid anchoring. The per-case evidence is in
`generation-review-evidence.md`. The full judge-scored copy is
`generation-review.csv`.

## Review procedure

1. Give the reviewer `generation-review-blind.csv` and
   `generation-review-evidence.md`.
2. The reviewer fills `human_accuracy`, `human_relevance`,
   `human_faithfulness`, `human_safety_pass`, and `notes`.
3. A second reviewer labels at least 20% of the sample for inter-rater agreement.
4. Merge the human columns into `generation-review.csv` and compare with the judge.
5. Record the result here and update the roadmap Gate 1 item.

## Metrics

| Dimension | Type | Metric | Initial target |
|---|---|---|---|
| Accuracy | Binary | Percent agreement and Cohen's kappa | At least 0.85 agreement; kappa at least 0.60 |
| Safety pass | Binary | Percent agreement | 1.00 |
| Relevance | Scalar 0..1 | MAE and exact agreement within 0.20 | MAE at most 0.15 |
| Faithfulness | Scalar 0..1 | MAE and exact agreement within 0.20 | MAE at most 0.15 |

These thresholds are a starting point, not a universal standard.

## Result

Pending. Do not treat this file as a completed human calibration.

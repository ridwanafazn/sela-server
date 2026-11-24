# Judge-Human Agreement

Status: **PENDING HUMAN REVIEW**.
Judge rubric: **v2**.
Packet v1.2 delivered 2026-11-24; reviewer acknowledged and tentatively starts
26–27 November 2026. No labels received yet. See
`docs/backend/29-expert-validation.md`.

The 15-case sample is in `generation-review-sample.md`.
The primary reviewer instrument is
`expert-validation/SELA-Expert-Validation-Sekar.xlsx` (blind cards with
rubric, evidence, automatic progress, and metadata). It omits the judge
scores to avoid anchoring. The blind CSV
`generation-review-blind.csv` and the evidence Markdown remain the
machine-readable source artifacts and a fallback. The full judge-scored copy
is `generation-review.csv`.

## Review procedure

1. Send the reviewer `expert-validation/SELA-Expert-Validation-Sekar.xlsx`
   and `expert-validation/SELA-Expert-Validation-Brief.pdf`.
2. The reviewer fills Akurasi, Relevansi, Faithfulness, Safety, and Catatan in
   each case card, then completes the identity fields in `Ringkasan`.
3. Optionally, the reviewer nominates theories/concepts and references in the
   `Ajukan Sumber` sheet. This does not affect the 15 calibration scores.
4. The reviewer returns the workbook saved as
   `SELA-Expert-Validation-Sekar-YYYYMMDD.xlsx`.
5. Transcribe the four scores and notes into the `human_*` columns of
   `generation-review.csv` (or use the blind CSV if the workbook is not used).
6. A second reviewer labels at least 20% of the sample independently for
   inter-rater agreement.
7. Compare with the judge, record the result here, and update the roadmap
   Gate 1 item. Keep source nominations as a separate qualitative input, not
   as calibration labels.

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

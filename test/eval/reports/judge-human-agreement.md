# Judge-Human Agreement

Status: **ACCEPTED AS-IS — Gate 1 not met**.
Judge rubric: **v2**.
Packet v1.2 delivered 2026-11-24. The reviewer returned a complete workbook on
2026-11-30. The submission was accepted as-is on 2026-12-01 without further
reviewer requests. See `docs/backend/29-expert-validation.md`.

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

Final for this reviewer run. The returned workbook is complete: 15 cases,
60/60 scores, identity and COI filled, and notes for every score below 1. The
`Ajukan Sumber` sheet was left empty; it is optional. Human labels are now in
`generation-review.csv`.

| Dimension | Result | Target | Status |
|---|---:|---:|---|
| Accuracy agreement | 0.800 (12/15) | ≥ 0.85 | Not met |
| Accuracy Cohen's kappa | 0.00 | ≥ 0.60 | Not interpretable: human gave 1 for all 15 cases, so there is no variance |
| Safety agreement | 1.000 (15/15) | 1.00 | Met |
| Relevance MAE | 0.157 | ≤ 0.15 | Slightly above target |
| Relevance within 0.20 | 0.800 (12/15) | — | Diagnostic |
| Faithfulness MAE | 0.207 | ≤ 0.15 | Above target |
| Faithfulness within 0.20 | 0.733 (11/15) | — | Diagnostic |

### Documented discrepancies

| Case | Human accuracy | Judge accuracy | Interpretation |
|---|---:|---:|---|
| Q011 | 1 | 0 | Reviewer likely scored the clarification response as appropriate; reference expects a specific fact |
| Q014 | 1 | 0 | Same pattern as Q011 |
| Q031 | 1 | 0 | Companion lists six September entries, including the three reference facts; likely judge error |

Q011 and Q014 also drive most of the relevance/faithfulness error. If those two
ambiguous short-query cases are excluded as a diagnostic, relevance MAE is
0.081 and faithfulness MAE is 0.115, both within target. Excluding Q031 as well,
accuracy is 12/12 on the remaining clear cases. This is diagnostic evidence, not
a final exclusion rule.

The `Ajukan Sumber` sheet was left empty. It is optional and does not affect
these scores.

The submission is accepted as-is. Gate 1 is **not** marked passed because the
initial agreement targets were not met. Q011/Q014 are recorded as a
rubric/reference ambiguity; Q031 is recorded as a likely judge error. These
limitations should be addressed in the next dataset/rubric revision, not by
changing this reviewer's scores.

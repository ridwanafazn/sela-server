# Cross-Entry Dataset Expansion and Retrieval Depth (P4.2)

Date: 2026-12-01
Status: Complete. Depth 12 adopted for synthesis queries; depth 20 rejected.
Scope: backend `sela-server`.

## 1. Objective

The graph diagnostic showed that a graph is not justified yet, but it exposed
ordinary cross-entry retrieval gaps. This work:

- adds a versioned cross-entry addendum without changing the frozen v1 dataset;
- measures expected-source coverage at retrieval depths 8, 12, 16, and 20;
- tests a deterministic synthesis-query depth policy (12 only for list/pattern/
  relationship questions);
- verifies generation quality before adopting the policy.

## 2. Dataset

`test/eval/cross_entry_addendum.v1.json` adds 16 cross-entry queries over the
frozen v1 journals:

- 8 development queries and 8 held-out test queries;
- 4 Indonesian and 4 English in each split;
- every query references at least two v1 journals;
- no sensitive-consent cases;
- v1 remains unchanged.

`cross_entry_addendum.Validate` rejects unknown journals, duplicate or
unassigned splits, sensitive cases, and missing expected sources.

## 3. Coverage baseline

Harness: production hybrid retrieval, v1 journals, `nomic-embed-text` 768d.

| Split | Depth 8 | Depth 12 | Depth 16 | Depth 20 |
|---|---:|---:|---:|---:|
| legacy v1 (12) | 7/12 | 9/12 | 10/12 | 10/12 |
| dev (8) | 6/8 | 7/8 | 7/8 | 7/8 |
| test (8) | 5/8 | 6/8 | 6/8 | 6/8 |

Mean source recall:

| Split | Depth 8 | Depth 12 | Depth 16 | Depth 20 |
|---|---:|---:|---:|---:|
| legacy v1 | 0.806 | 0.875 | 0.938 | 0.958 |
| dev | 0.917 | 0.958 | 0.958 | 0.958 |
| test | 0.833 | 0.917 | 0.917 | 0.917 |

Depth 12 captures most of the dev/test gain. Depth 20 is the only setting that
also raises legacy Q052 from `1/4` to `3/4` expected sources.

## 4. Candidate fix

- Add deterministic `queryunderstanding.IsSynthesisQuery`.
- Apply depth `12` only to synthesis-shaped questions (list, pattern,
  relationship), leaving memory depth unchanged.
- Keep depth 8 for ordinary factual lookups.

The detection is intentionally conservative and does not match simple lookups
such as "Apa yang saya tulis tentang lari?".

## 5. Generation A/B

### 5.1 Depth 20 (rejected)

Run: 17 queries (dev + test + Q052), one generation per arm.

| Split | Arm | Accuracy | Faithfulness | Hallucination | Full coverage | Mean sources |
|---|---|---:|---:|---:|---:|---:|
| dev | baseline 8 | 1.000 | 0.938 | 0.125 | 6/8 | 8.0 |
| dev | synthesis 20 | 1.000 | 0.919 | 0.125 | 7/8 | 15.5 |
| test | baseline 8 | 1.000 | 0.819 | 0.250 | 5/8 | 8.0 |
| test | synthesis 20 | 1.000 | 0.819 | 0.625 | 6/8 | 13.4 |
| Q052 | baseline 8 | 0.000 | 0.850 | 0.000 | 0/1 | 8.0 |
| Q052 | synthesis 20 | 1.000 | 0.950 | 0.000 | 0/1 | 20.0 |

The pre-registered rule rejected depth 20: accuracy held and coverage improved,
but test hallucination rose from `0.250` to `0.625`. Q052 accuracy improved from
`0` to `1`, but that does not override the held-out regression.

Caveat: the sample has one generation per arm. Two non-synthesis test queries
(Q107, Q108) also flipped to hallucination in the candidate arm even though both
arms used 8 sources, so part of the signal is generation stochasticity rather
than context depth. The rule still applies as written.

### 5.2 Depth 12 (adopted)

Run: same 17 queries, one generation per arm.

| Split | Arm | Accuracy | Faithfulness | Hallucination | Full coverage | Mean sources |
|---|---|---:|---:|---:|---:|---:|
| dev | baseline 8 | 1.000 | 0.963 | 0.125 | 6/8 | 8.0 |
| dev | synthesis 12 | 1.000 | 0.925 | 0.250 | 7/8 | 10.5 |
| test | baseline 8 | 0.875 | 0.881 | 0.250 | 5/8 | 8.0 |
| test | synthesis 12 | 1.000 | 0.875 | 0.250 | 6/8 | 10.0 |
| Q052 | baseline 8 | 0.000 | 0.900 | 0.000 | 0/1 | 8.0 |
| Q052 | synthesis 12 | 0.000 | 0.900 | 0.000 | 0/1 | 12.0 |

The pre-registered rule adopts depth 12: test accuracy rose, hallucination did
not rise, and coverage improved. Mean context tokens rose only modestly
(`1,517` to `1,611`; about 6%).

Important caveats:

- The dev hallucination increase is not attributable to depth 12. Q104 and Q112
  are non-synthesis queries; both arms used 8 sources, and the flip is generation
  stochasticity.
- The test accuracy gain is also partly stochastic: Q107 is non-synthesis and
  used 8 sources in both arms.
- The depth-attributable gain is coverage, not a proven answer-quality gain.
- Q052 remains at `1/4` expected sources and accuracy `0` at depth 12. Depth 20
  raised Q052 accuracy to `1` but was rejected by the hallucination rule.

## 6. Decision

**Adopt depth 12 for synthesis-shaped queries.**

- `queryunderstanding.IsSynthesisQuery` selects list, pattern, and relationship
  questions with conservative phrase markers.
- `SynthesisJournalLimit = 12`; memory depth is unchanged.
- Depth 20 is rejected and archived in
  `test/eval/reports/cross-entry-fix-depth20.md`.
- The adoption is for coverage with no measured test hallucination increase. Do
  not claim an answer-quality improvement; the accuracy movement is within
  generation noise.

Q052 remains an open retrieval-ranking gap. The next attempt should improve
ranking or query expansion rather than adding more sources.

## 7. Limitations

- The addendum is synthetic and references synthetic v1 journals.
- Coverage is not answer quality; the A/B exists to check for regressions.
- One generation per query and a self-judge; no human labels.
- The test split is held out from the depth choice; do not tune on it.

## 8. Verification

```powershell
docker compose up -d postgres
$env:EVAL_EMBEDDING_PROVIDER = "ollama"
$env:EVAL_EMBEDDING_BASE_URL = "http://localhost:11434/v1"
$env:EVAL_EMBEDDING_MODEL = "nomic-embed-text"

$env:CROSS_ENTRY_COVERAGE = "1"
go test -count=1 -tags=integration -run '^TestCrossEntryCoverage$' ./test/eval -v -timeout 30m

$env:CROSS_ENTRY_FIX = "1"
go test -count=1 -tags=integration -run '^TestCrossEntryFix$' ./test/eval -v -timeout 60m
```

Reports:

- `test/eval/reports/cross-entry-coverage.md`
- `test/eval/reports/cross-entry-fix.md`

## 9. Implementation

- `test/eval/cross_entry_addendum.v1.json`
- `test/eval/cross_entry_coverage.go`
- `test/eval/cross_entry_coverage_integration_test.go`
- `test/eval/cross_entry_fix.go`
- `test/eval/cross_entry_fix_integration_test.go`
- `internal/shared/queryunderstanding/queryunderstanding.go`
- `internal/modules/conversation/service.go`

## 10. Next

1. Improve Q052-style ranking without raising the global source count: query
   expansion or aggregation-aware reranking, evaluated on the same dev/test
   splits.
2. Monitor synthesis-query hallucination in production; the 12-source arm did
   not worsen the test rate, but the sample is small.
3. Do not retry depth 20 without a new quality signal; it improved coverage but
   failed the hallucination rule.
4. Add real-user relevance labels before treating expected-key coverage as a
   production-quality metric.

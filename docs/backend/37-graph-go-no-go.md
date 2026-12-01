# Graph Go/No-Go Diagnostic (P4.2)

Date: 2026-12-01
Status: Run complete. Decision: **no-go**.
Scope: backend `sela-server`.

## 1. Question

Does Sela need a temporal or memory graph for cross-entry questions?

The pre-registered hypothesis is that a graph is justified only when
cross-entry failures are dominated by missing relational links, not by ordinary
retrieval or generation errors.

## 2. Dataset and annotation

- Source: the 12 `cross_entry` queries in `test/eval/dataset.v1.json`.
- Annotation: `test/eval/graph_diagnostic.v1.json`, a manual label per query:
  - `relational`: the answer depends on linking facts or effects across entries;
  - `aggregation`: the answer lists or summarizes independent facts.
- The annotation covers every cross-entry query and is validated in unit tests.

## 3. Method

1. Seed the v1 corpus into a disposable PostgreSQL database with
   `nomic-embed-text` (768 dimensions).
2. Run the production hybrid retrieval for each cross-entry query.
3. Measure expected-source coverage: retrieved expected keys / expected keys.
4. Generate an answer with the production Companion prompt and judge it with
   rubric v2.
5. Classify failures with the existing generation failure taxonomy.
6. Apply the decision rule below.

## 4. Pre-registered decision rule

A graph is a **go** only if all three conditions hold:

1. relational share of cross-entry queries is at least 50%;
2. at least 25% of relational queries miss an expected source;
3. relational generation accuracy is below 0.80.

Otherwise the decision is **no-go** for now. A no-go does not prove a graph
would fail; it says the current evidence does not justify building one.

## 5. Results

Run: 2026-12-01, `deepseek-v4.1-flash` generation and judge,
`nomic-embed-text` 768-dimensional embeddings, 12 cross-entry queries.

| Metric | Value |
|---|---:|
| Cross-entry queries | 12 |
| Relational | 8 |
| Aggregation | 4 |
| Full source coverage | 7/12 |
| Mean source recall | 0.806 |
| Generation accuracy | 0.917 |
| Relational accuracy | 1.000 (8/8) |
| Relational coverage misses | 3/8 |
| Hallucinations | 1 |

The three pre-registered conditions:

| Condition | Threshold | Measured | Pass |
|---|---:|---:|---|
| Relational share | ≥ 0.50 | 0.667 (8/12) | yes |
| Relational coverage-miss rate | ≥ 0.25 | 0.375 (3/8) | yes |
| Relational accuracy | < 0.80 | 1.000 (8/8) | no |

Retrieval coverage details:

- Q043 (relational): missing J013, answered correctly.
- Q048 (relational): missing J023, answered correctly but judged as a
  hallucination; this is the one hallucination in the run.
- Q054 (relational): missing J011, answered correctly.
- Q051 and Q052 (aggregation): missing expected sources; Q052 was the single
  accuracy failure.
- Q052 is the clearest retrieval gap: 1/4 expected sources retrieved.

## 6. Decision

**NO-GO.**

The relational share and relational coverage-miss conditions pass, but relational
generation accuracy is `1.000`, well above the pre-registered `< 0.80` threshold.
The model answered every relational question correctly even when one expected
source was missing. The evidence therefore does not justify a graph now.

This is not a claim that a graph would fail. It says a graph is not the next
bottleneck. The observed gaps are ordinary retrieval coverage (especially
aggregation Q052) plus one relational hallucination despite a correct answer.
A graph should be reconsidered when a larger cross-entry set shows both
relational coverage misses and a drop in relational accuracy, or when the
product adds multi-hop questions whose answers require links absent from the
retrieved text.

## 7. Limitations

- Twelve synthetic cross-entry queries; manual shape labels.
- One generation per query and a self-judge; no human labels.
- Accuracy can mask a hallucination: Q048 is scored correct but has
  `hallucination = 1`, so the relational `1.000` is not a clean pass.
- Expected journal keys are an evaluation construct, not production relevance
  labels.
- The rule is a research/product gate, not a universal threshold.

## 8. Verification

```powershell
docker compose up -d postgres
$env:GRAPH_DIAGNOSTIC = "1"
$env:EVAL_EMBEDDING_PROVIDER = "ollama"
$env:EVAL_EMBEDDING_BASE_URL = "http://localhost:11434/v1"
$env:EVAL_EMBEDDING_MODEL = "nomic-embed-text"
go test -count=1 -tags=integration -run '^TestGraphDiagnostic$' ./test/eval -v -timeout 30m
```

Report: `test/eval/reports/graph-diagnostic.md`.

## 9. Implementation

- `test/eval/graph_diagnostic.v1.json`
- `test/eval/graph_diagnostic.go`
- `test/eval/graph_diagnostic_test.go`
- `test/eval/graph_diagnostic_integration_test.go`

## 10. Next

Do not build a graph now. Revisit only when a larger cross-entry set shows both
relational coverage misses and sub-0.80 relational accuracy, or when the product
adds multi-hop questions whose answers require links absent from retrieved text.

The more immediate cross-entry gap is aggregation retrieval coverage (Q052:
1/4 expected sources). The P4.2 cross-entry expansion added 16 queries and
adopted synthesis depth 12, improving held-out coverage `5/8 -> 6/8` with no test
hallucination increase. Q052 remains `1/4`, so ranking/query expansion is still
the lower-cost next step. See
`docs/backend/38-cross-entry-retrieval-expansion.md`. The graph decision should
be rerun after that change, not assumed.

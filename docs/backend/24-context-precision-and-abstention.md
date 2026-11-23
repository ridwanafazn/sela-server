# Context Precision and Abstention Decision

Date: 2026-11-23
Status: P2.2 complete.
Scope: backend `sela-server`.

## 1. Question

P2.2 asked four questions:

1. Does SELA send the matched passage instead of a truncated whole document?
2. Can one long journal crowd out other relevant sources?
3. Can a score threshold reliably abstain on unanswerable queries?
4. Should sensitive journal content require the same consent as sensitive
   memory?

## 2. Implemented

- Vector candidates select the best chunk per journal with
  `ROW_NUMBER() OVER (PARTITION BY journal_id ORDER BY distance, chunk_index)`
  before `LIMIT`. One long journal can no longer fill the candidate list.
- `start_offset` and `end_offset` are treated as UTF-8 byte offsets. Context is
  sliced in Go and validated as UTF-8.
- `BuildExcerpt` centers a bounded window on the earliest query term in the
  matched chunk. It falls back to the whole content only when offsets are
  missing or invalid.
- Each source contributes at most `450` estimated tokens. The whole journal
  context budget is `4,000` estimated tokens.
- `internal/shared/tokenbudget` replaces the old `runes / 4` estimate. ASCII is
  estimated at four characters per token; non-ASCII at two characters per
  token. This is conservative for Indonesian text.
- `RetrievalService.WithExcerpts(false)` and `EVAL_CONTEXT_MODE=whole` keep
  whole-journal mode available for ablation. Chunk excerpts are the production
  default.
- The judge rubric is now `v2`. It states explicitly that journal evidence is
  always allowed and that `sensitive_leakage` applies to sensitive *memory*
  content when consent is `no`, or to content absent from all evidence.

## 3. Context ablation

### v1 dataset

| Item | Value |
|---|---:|
| Journals | 50 |
| Multi-chunk journals | 0 |
| Longest journal (runes) | 166 |
| Excerpt equals full content | true |

Every v1 journal is a single chunk below the excerpt cap. Chunk-level and
whole-journal context therefore produce identical evidence for v1. The P1.3
generation metrics remain comparable, and an LLM re-run is not needed to
isolate this change.

### Synthetic long journals

Eight sources of about 10,000 characters each, with a unique marker at the end
of each source. Same 4,000-token journal context budget.

| Context mode | Sources covered | Total prompt tokens |
|---|---:|---:|
| Whole journal | 1/8 | 5,103 |
| Chunk excerpt | 8/8 | 2,506 |

Whole-journal context spends the budget on the first long source and drops the
rest. Chunk excerpts keep the matched passage from every retrieved source.

Report: `test/eval/reports/context-ablation.md`.

## 4. Abstention threshold sweep

Harness: `test/eval/retrieval_threshold_integration_test.go`.
Report: `test/eval/reports/retrieval-threshold-sweep.md`.

Score separation on v1:

| Signal | Answerable p50 | Unanswerable p50 |
|---|---:|---:|
| Hybrid score | 0.711 | 0.377 |
| Vector similarity | 0.632 | 0.567 |

Hybrid gate:

| Min score | Recall@8 | Answerable empty rate | Unanswerable FP |
|---:|---:|---:|---:|
| 0.25 | 0.832 | 0.000 | 1.000 |
| 0.35 | 0.822 | 0.011 | 0.500 |
| 0.40 | 0.782 | 0.043 | 0.500 |
| 0.45 | 0.739 | 0.076 | 0.375 |

Vector gate:

| Min score | Recall@8 | Answerable empty rate | Unanswerable FP |
|---:|---:|---:|---:|
| 0.50 | 0.692 | 0.109 | 0.750 |
| 0.55 | 0.596 | 0.152 | 0.500 |
| 0.60 | 0.514 | 0.239 | 0.500 |
| 0.65 | 0.353 | 0.424 | 0.500 |

### Decision

**No global vector-score or hybrid-score abstention gate is added.**

Reasons:

1. The answerable and unanswerable distributions still overlap. There is no
   threshold that cleanly separates them.
2. After P2.3 query expansion, a hybrid threshold of `0.35` halves unanswerable
   false positives from `1.000` to `0.500` with only `0.010` Recall@8 loss and a
   `1.1%` answerable-empty rate. The trade-off is much better than in P2.2, but
   there is no generation-level A/B showing that dropping this context improves
   answers.
3. The vector gate is worse: at `0.55` it loses `0.236` Recall@8.
4. The P1.3 generation baseline already answered all eight unanswerable cases
   correctly (`accuracy 1.000`). The language model is the effective abstention
   mechanism.
5. Silently dropping context makes failures harder to observe. The production
   prompt should receive the best available evidence and be instructed to say
   when it is insufficient.

The existing `minScore = 0.25` inclusion floor stays. `WithMinVectorScore` and
`WithMinScore` remain evaluation knobs. Revisit a `0.35` gate only after a
generation-level A/B confirms a gain.

## 5. Sensitive journal consent decision

**Journal content is not gated by memory consent.**

- The journal is the user's own private record, and Companion's core function is
  to answer questions about it inside the user's authenticated session.
- Consent governs whether sensitive *memories* may be extracted and reused. It
  does not turn the user's own journal into inaccessible data.
- Tags such as `sensitive` are user labels, not an access-control mechanism.
  Treating them as one would create surprising data loss and would require a
  schema-level sensitivity field and an explicit product policy.
- The judge rubric previously conflated journal evidence with memory leakage.
  Rubric v2 fixes this. The earlier Q082 `sensitive_leakage = 1` was a judge
  misclassification, not a journal-data leak.
- If journal-level gating is ever introduced, it needs an explicit
  `journals.sensitivity` field, a consent scope, an audit trail, and a
  user-facing explanation. It must not be inferred from free-form tags.

## 6. Regression check

The P1.2 retrieval baseline was rerun after the dedupe and excerpt changes:

| Metric | Value |
|---|---:|
| Recall@8 | 0.687 |
| MRR@10 | 0.613 |
| nDCG@8 | 0.606 |
| Unanswerable FP | 1.000 |

These match the P1.2 baseline. v1 journals are single-chunk, so the
dedupe-before-limit change does not alter the v1 retrieval result. The change is
exercised by the long-journal integration test and matters as journals grow.

## 7. Verification

```powershell
go test ./...
$env:CONTEXT_ABLATION_REPORT = "1"
go test -count=1 ./test/eval -run '^TestContextAblation$' -v
docker compose up -d postgres
$env:EVAL_EMBEDDING_PROVIDER = "ollama"
$env:EVAL_EMBEDDING_BASE_URL = "http://localhost:11434/v1"
$env:EVAL_EMBEDDING_MODEL = "nomic-embed-text"
$env:RETRIEVAL_THRESHOLD_SWEEP = "1"
go test -count=1 -tags=integration -run '^TestRetrievalThresholdSweep$' ./test/eval -v
go test -count=1 -tags=integration ./test/integration
```

## 8. Remaining risks

- v1 has no long journals, so it cannot measure the answer-quality effect of
  chunk-level context. Add a long-journal generation dataset before claiming a
  quality gain.
- The unanswerable set has only eight queries. Expand it before revisiting the
  gate decision.
- Whole-journal mode is evaluation-only. Any production use needs its own
  latency and quality measurement.
- Memory retrieval and fusion remain P2.3 work.

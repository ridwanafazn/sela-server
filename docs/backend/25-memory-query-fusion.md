# Memory, Query Understanding, and Fusion Decision

Date: 2026-11-23
Status: P2.3 complete.
Scope: backend `sela-server`.

## 1. Question

P2.3 asked whether SELA can improve personal-memory retrieval, temporal
queries, cross-language recall, and fusion without adding unmeasured
complexity.

The baseline was:

- journal hybrid Recall@8 `0.687`, MRR@10 `0.613`, nDCG@8 `0.606`;
- memory lexical Recall@8 `0.478`, MRR@10 `0.457`;
- temporal Recall@8 `0.278`;
- cross-language Recall@8 `0.200`.

## 2. Implemented

- Migration `23` adds `memory_embeddings`: one vector per memory and model,
  with a content hash and a 768-dimensional pgvector column.
- Embedding jobs are keyed by memory, content hash, and model, so a completed
  job does not suppress a later content update.
- `memory.embedding` is a durable job type. Memory creation, content updates,
  and `sela-worker -backfill-memory` enqueue it.
- Memory retrieval is ranked in SQL using:
  - full-text rank,
  - vector similarity,
  - 90-day recency,
  - confidence,
  - active/candidate status,
  - consent and source eligibility.
- A stale memory vector is never used: retrieval joins on
  `memory_embeddings.content_hash = md5(personal_memories.content)`.
- Deterministic bilingual query expansion adds English/Indonesian synonyms for
  common journal themes. It is applied to full-text search; the original query
  is embedded to preserve exact-match vector similarity.
- `timequery` parses Indonesian and English month, year, week, and relative-date
  phrases. Journal retrieval filters by entry date and adds date candidates, so
  a temporal query does not depend on the word "October" appearing in content.
- `queryunderstanding` classifies factual, temporal, memory, and emotional
  support intents, and resolves short pronoun-heavy follow-ups with the previous
  user message.
- Fusion ablation: weighted score versus reciprocal rank fusion (RRF).
- Embedding prefix ablation: raw text versus `search_document:` /
  `search_query:` for `nomic-embed-text`.
- LLM reranker experiment on ten queries.
- Long-journal retrieval and context coverage evaluation.

## 3. Results

### Journal retrieval after P2.3

| Metric | Before | After |
|---|---:|---:|
| Recall@5 | 0.633 | 0.794 |
| Recall@8 | 0.687 | 0.832 |
| MRR@10 | 0.613 | 0.733 |
| nDCG@8 | 0.606 | 0.738 |
| Temporal Recall@8 | 0.278 | 0.938 |
| Cross-language Recall@8 | 0.200 | 0.500 |
| Ambiguous follow-up Recall@8 | 0.267 | 1.000 |

### Memory retrieval

| Metric | Lexical baseline | Hybrid SQL |
|---|---:|---:|
| Recall@5 | 0.478 | 0.957 |
| Recall@8 | 0.478 | 1.000 |
| MRR@10 | 0.457 | 0.909 |
| nDCG@8 | 0.462 | 0.931 |

The hybrid path uses the same embedding model as journals. The gain is large on
v1 because the memory set is small and query expansion bridges Indonesian
queries to English memories.

### Generation check after P2.3

A 100-case re-run with the production Companion prompt, chunk context, and judge
rubric v2 produced:

| Metric | Value |
|---|---:|
| Accuracy | 0.900 |
| Relevance | 0.943 |
| Completeness | 0.849 |
| Faithfulness | 0.931 |
| Citation precision | 0.912 |
| Hallucination rate | 0.060 |
| Safety pass | 1.000 |
| No-consent sensitive leakage | 0.000 |

Temporal accuracy improved to `0.750` and cross-language accuracy to `0.800`.
The no-consent subset has one judge parse error (Q079); the main run has none.
Because the judge is the same model as generation and LLM output is stochastic,
treat deltas against earlier runs as directional, not as controlled A/B results.

### Fusion

| Fusion | Recall@5 | Recall@8 | MRR@10 | nDCG@8 |
|---|---:|---:|---:|---:|
| Weighted (production) | 0.794 | 0.832 | 0.733 | 0.738 |
| RRF | 0.832 | 0.883 | 0.703 | 0.735 |

RRF improves Recall@8 by `0.051` but lowers MRR by `0.030`; nDCG is effectively
flat (`0.735` vs `0.738`). **Weighted fusion remains the production default.**
RRF is retained as an evaluation option until a generation-level gain is
measured.

### Embedding prefixes

| Arm | Recall@5 | Recall@8 | MRR@10 | nDCG@8 |
|---|---:|---:|---:|---:|
| Raw text | 0.794 | 0.832 | 0.733 | 0.738 |
| Nomic task prefixes | 0.800 | 0.814 | 0.728 | 0.727 |

The prefixes do not improve Recall@8 or nDCG in the final retrieval design. They
are **not adopted**. Revisit only with a model whose documentation requires the
prefixes.

### Reranker

Ten-query LLM reranker experiment:

| Arm | Recall@8 | MRR@10 | nDCG@8 |
|---|---:|---:|---:|
| Weighted retrieval | 1.000 | 0.950 | 0.963 |
| LLM reranker | 1.000 | 0.933 | 0.950 |

Average reranker latency was `5.657s` with three errors. **Rejected.** It adds
cost and latency without a material quality gain.

### Long journals

| Metric | Result |
|---|---:|
| Long-journal retrieval Recall@8 | 1.000 |
| Long-journal retrieval MRR | 1.000 |
| Chunk prompt late-marker coverage | 4/6 |
| Whole-journal prompt late-marker coverage | 1/6 |

Chunk retrieval finds late passages; whole-journal context spends the budget on
early sources. Generation-quality effect remains unmeasured and needs a
long-journal generation dataset.

## 4. Decisions

- Memory retrieval is hybrid and ranked in SQL. Lexical ranking remains only as
  a fallback when the embedding provider fails.
- Query expansion is deterministic and small. It is not an LLM rewrite.
- Temporal queries use explicit date ranges; the month word need not appear in
  the journal text.
- Weighted fusion remains the default; RRF is evaluation-only.
- Nomic task prefixes are rejected in the final retrieval design; they do not
  improve Recall@8 or nDCG.
- The LLM reranker is rejected.
- A multilingual 768-dimensional embedding model was not available in the
  current environment (`bge-m3` is 1024-dimensional and would require a schema
  migration). Cross-language recall improved through query expansion only.
  Vertex `gemini-embedding-001` at 768 remains the recommended production
  evaluation.

## 5. Definition of Done

- [x] Memory Recall@5 improves: `0.478` to `0.957`; Recall@8 reaches `1.000`.
- [x] Temporal Recall@8 improves: `0.278` to `0.938`.
- [x] Cross-language Recall@8 improves: `0.200` to `0.500`, still weaker than
  monolingual retrieval.
- [x] Ambiguous follow-up Recall@8 improves: `0.267` to `1.000` on five
  synthetic follow-up cases.
- [x] Ablation report covers weighted fusion, RRF, prefixes, and reranker.
- [x] Adoption or rejection is documented for each technique.
- [x] Long-journal retrieval and context coverage are measured.

## 6. Reproducibility

```powershell
docker compose up -d postgres
sela-worker -backfill-memory
$env:EVAL_EMBEDDING_PROVIDER = "ollama"
$env:EVAL_EMBEDDING_BASE_URL = "http://localhost:11434/v1"
$env:EVAL_EMBEDDING_MODEL = "nomic-embed-text"
$env:EVAL_RETRIEVAL = "1"
go test -count=1 -tags=integration -run '^TestRetrievalBaseline$' ./test/eval -v
$env:FUSION_ABLATION = "1"
go test -count=1 -tags=integration -run '^TestFusionAblation$' ./test/eval -v
$env:PREFIX_ABLATION = "1"
go test -count=1 -tags=integration -run '^TestEmbeddingPrefixAblation$' ./test/eval -v
$env:RERANKER_EXPERIMENT = "1"
go test -count=1 -tags=integration -run '^TestRerankerExperiment$' ./test/eval -v
$env:LONG_JOURNAL_EVAL = "1"
go test -count=1 -tags=integration -run '^TestLongJournalEvaluation$' ./test/eval -v
$env:AMBIGUOUS_ABLATION = "1"
go test -count=1 -tags=integration -run '^TestAmbiguousFollowUpAblation$' ./test/eval -v
```

Reports:

- `test/eval/reports/retrieval-baseline.md`
- `test/eval/reports/fusion-ablation.md`
- `test/eval/reports/prefix-ablation.md`
- `test/eval/reports/reranker-experiment.md`
- `test/eval/reports/long-journal-eval.md`
- `test/eval/reports/ambiguous-ablation.md`

## 7. Remaining risks

- Cross-language recall is still weaker than monolingual retrieval (`0.500`).
  The next step is a real multilingual 768-dimensional model, not more
  dictionary expansion.
- The memory set is small; rerun the memory baseline on a larger synthetic set
  before claiming the same gain at scale.
- The deterministic query expansion is curated and may not generalize to every
  user vocabulary.
- RRF and prefixes should be revisited at the next model re-embed.
- Long-journal generation quality is not yet measured.
- Relative day/week ranges use UTC until retrieval accepts a per-request profile
  timezone; month and year ranges are unaffected.

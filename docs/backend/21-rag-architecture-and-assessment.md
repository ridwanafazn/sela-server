# RAG Architecture and Assessment

Date: 2026-11-23
Status: Assessment complete. P0, P1.3 engineering, P2.1, P2.2, P2.3, P3.1,
P3.2, and P3.3 engineering checks are complete. Human judge calibration was
accepted as-is on 2026-12-01; initial agreement targets were not met. P4.1 is
complete. P4.2 is partial and paused for the launch freeze; backend API code
for free closed beta is complete. See `docs/backend/39-launch-readiness.md`.
Scope: backend `sela-server`.

## 1. Purpose

This document records the shared understanding of what RAG is, why SELA uses
it, what data SELA actually retrieves, which components are present, and where
the current implementation falls short of production-grade RAG.

It is the reference for the execution roadmap in
`docs/backend/22-rag-production-readiness-roadmap.md`.

The assessment is based on:

- direct code inspection of the repository,
- the existing architecture and AI design documents,
- unit, integration, and evaluation tests already in the repository,
- the RAG-Anything framework and paper as a reference architecture and
  evaluation methodology.

It is not a runtime benchmark. No representative production dataset or live
model quality run was performed for this assessment.

## 2. What RAG Is

Retrieval-Augmented Generation (RAG) is an architecture in which a language
model does not answer only from its parametric knowledge. At request time, the
system:

1. retrieves relevant external content,
2. adds that content to the model context,
3. generates an answer grounded in the retrieved content.

A useful analogy is an open-book exam: the model is the reader, and RAG is the
process that finds and opens the relevant pages before the reader answers.
The model still reasons; RAG supplies evidence.

RAG is a pattern, not a library, model, or database. A RAG system can retrieve
from:

- relational rows,
- full-text indexes,
- vector embeddings,
- knowledge graphs,
- APIs and tools,
- or a combination of these.

### 2.1 What RAG is not

- RAG is not vector search alone. Vector search is one retrieval channel.
- RAG is not a guarantee against hallucination. It reduces risk only when
  retrieval and grounding are good.
- RAG is not fine-tuning. Fine-tuning changes model behavior; RAG supplies
  knowledge at inference time.
- RAG is not a replacement for the source database. The database remains the
  source of truth; retrieval selects context.
- RAG is not unlimited context. It selects a bounded, relevant subset.

## 3. Why RAG for SELA

SELA is a personal journaling and reflection product. Its product principles
make RAG the appropriate architecture:

- **Personal-first**: the user's journal is the primary source of personal
  context.
- **Evidence-aware**: insights must be grounded in available context and
  distinguish facts from hypotheses.
- **User agency**: users can inspect, correct, reject, and delete memories.
- **Privacy by default**: personal content must be protected throughout its
  lifecycle.
- **Simple experience, intelligent system**: retrieval and orchestration stay
  on the backend.

### 3.1 Alternatives considered

| Approach | Strength | Weakness for SELA | Fit |
|---|---|---|---|
| Prompt engineering / long-context stuffing | Simple; no retrieval infrastructure | Expensive and slow for years of journals; context limits; lost-in-the-middle | Low for long-term context |
| Fine-tuning / LoRA | Strong for tone, format, and stable behavior | Cannot safely store/delete per-user journal facts; stale; privacy risk; expensive to update | Low for personal knowledge |
| Continued pretraining | Deep domain adaptation | Very expensive; slow; catastrophic forgetting; per-user data is unsuitable | Not applicable |
| Keyword / BM25 search | Fast, exact, explainable | No semantic recall; does not synthesize an answer | Partial (one retrieval channel) |
| Semantic / vector search | Captures paraphrase and meaning | No exact-match guarantee; does not synthesize alone | Partial (one retrieval channel) |
| Knowledge graph / GraphRAG | Multi-hop and relational reasoning | Expensive to build and maintain; extraction errors; unnecessary before evidence | Future option |
| Tool calling / API / SQL | Exact and real-time for structured data | Not for unstructured personal narrative | Complementary |
| Agent memory | Long-term personalization | Complex; privacy-sensitive; retrieval quality is hard | Future option |
| Rules / templates / no LLM | Deterministic, cheap, safe | Not flexible enough for reflection | Complementary for safety |

### 3.2 Decision

SELA SHOULD use hybrid RAG for personal journal context, combined with:

- structured memory,
- deterministic safety escalation,
- prompt-level evidence rules,
- SQL as the source of truth.

Fine-tuning is not appropriate for storing user journals. It MAY be considered
later only for stable behavior or tone, not for personal facts.

RAG is the right choice because the source of truth is:

- private,
- user-specific,
- frequently changing,
- required to be deletable,
- required to be traceable to evidence.

## 4. Reference Framework: RAG-Anything

RAG-Anything (`HKUDS/RAG-Anything`) is a multimodal document RAG framework
built on LightRAG. Its paper is arXiv:2510.12323.

It is a useful reference, but it is **not an evaluation standard or
certification**. Its benchmark is multimodal document question answering on
DocBench and MMLongBench, not personal journal reflection.

### 4.1 What we borrowed

- The end-to-end architecture checklist: ingestion, parsing, content
  analysis, indexing, retrieval, synthesis.
- The evaluation methodology: representative dataset, retrieval/generation
  metrics, LLM-as-judge, ablation studies.
- The engineering checklist: real tokenizer, token budgets, citations,
  metrics callbacks, retries with jitter, failure-mode documentation.
- The failure-mode mindset: do not assume retrieval is correct just because
  the pipeline runs.

### 4.2 What is not applicable to SELA

- MinerU, Docling, and PaddleOCR parsing of PDFs and Office documents.
- Image, table, equation, audio, and video processors.
- A mandatory dual-graph or knowledge graph. This is an advanced option, not a
  baseline requirement for text journals.
- VLM-enhanced queries. SELA journals are currently text.

### 4.3 Evidence from the RAG-Anything paper

The paper reports on DocBench and MMLongBench:

- RAG-Anything overall: 63.4% and 42.8% accuracy.
- Chunk-only baseline: 60.0% on DocBench.
- Without reranker: 62.4% on DocBench.
- Full system: 63.4% on DocBench.

The ablation suggests that structure-aware retrieval contributed more than the
reranker in that benchmark. This does not automatically transfer to SELA, but
it is a reason not to adopt a reranker or graph blindly without measurement.

## 5. SELA's Current RAG Architecture

### 5.1 Companion

The Companion is the primary RAG path:

```text
User message
    |
    +--> expand query terms + detect date range + resolve follow-up
    |
    +--> embed query
    |       |
    |       +--> pgvector top-30 chunks
    |       |       |
    |       |       +--> best per journal
    |       |
    |       +--> hybrid memory ranking in SQL
    |
    +--> full-text search top-30 journals
    |
    +--> date candidates for temporal queries
    |
    v
Merge + deduplicate
Score = 0.55 * vector similarity
      + 0.35 * normalized full-text score
      + 0.10 * recency (90-day half-life)
Minimum score 0.25; top-8 journals, top-5 memories
    |
    v
Context assembly
  journal excerpts + memories + recent messages
  system prompt v2 with untrusted-context rules
    |
    v
LLM response
```

Implemented in:

- `internal/modules/journal/embedding.go`
- `internal/modules/journal/chunker.go`
- `internal/modules/journal/retrieval.go`
- `internal/modules/journal/repository.go`
- `internal/modules/conversation/service.go`
- `internal/modules/conversation/prompt.go`
- `internal/modules/memory/service.go`
- `internal/modules/memory/repository.go`

### 5.2 Insight generation

Insight generation is not semantic retrieval over the whole corpus. It selects:

- up to 20 active journals in the requested period,
- up to 20 user messages in the period,
- up to 10 active memories,

then assembles a bounded context and asks the model for an evidence-backed
insight. It validates that every evidence source was actually included and
belongs to the user.

This is grounded generation with a period window, not query-driven retrieval.

Implemented in `internal/modules/insight/generation.go`.

### 5.3 Per-entry journal analysis

Journal analysis sends only one owned, active journal entry to the provider.
It does not retrieve memories, conversations, or other entries. This is
single-document analysis by design.

Implemented in `internal/modules/journalanalysis/generation.go`.

### 5.4 Unified search

`GET /search` is a user-initiated discovery endpoint. It uses PostgreSQL
full-text search across journals, memories, insights, and analyses. It is not
the Companion retrieval path and it is not semantic search.

Implemented in `internal/modules/search/repository.go`.

### 5.5 What is "the book"?

The "book" SELA opens is the user's own journal, not a general knowledge base.

| Layer | Table | Role |
|---|---|---|
| Book content | `journals` | Source of truth for journal text |
| Semantic index | `journal_embeddings` | Vectors, offsets, hashes; not the source text |
| Keyword index | `journals.search_vector` | Generated `tsvector` + GIN |
| Structured notes | `personal_memories` | Distilled personal context |
| Note provenance | `memory_sources` | Links memories to journal or message sources |
| Short-term context | `messages` | Recent conversation turns |
| Generated output | `insights`, `journal_analyses` | Not source material for Companion retrieval |

Important consequences:

- A fresh database has an empty book. If the user has never written a journal,
  Companion retrieval returns no journal context.
- `journal_embeddings` is an index, not a copy of the book.
- SELA does not read PDFs, web pages, product documentation, psychology books,
  or a global knowledge base at runtime.
- The model's general knowledge is separate from RAG.

### 5.6 What SELA does not read

- External websites or search engines.
- Uploaded PDFs or Office documents.
- The repository documentation.
- A curated clinical or psychological knowledge base.
- Other users' journals.

Crisis resources are static safety configuration, not retrieved knowledge.

## 6. Component Completeness

### 6.1 Core RAG components

| Component | Status | Evidence / note |
|---|---|---|
| Data sources | Present | Active journals and user messages |
| Ingestion | Present | `journal.embedding` job on create/update |
| Parsing / normalization | Present for plain text | Journals are stored as text; no PDF parsing needed |
| Chunking | Present | 800-1200 tokens, 150-token overlap, offsets and hashes |
| Embedding | Present | 768 dimensions; fake, OpenAI-compatible, and Vertex adapters |
| Vector store | Present | pgvector `vector(768)` |
| Vector index | Benchmarked, not selected | P2.1 found no p50 win for a global HNSW/IVFFlat index; see `docs/backend/23-vector-index-decision.md` |
| Sparse index | Present | Generated `tsvector` + GIN |
| Retrieval | Present | Full-text, vector, date, and hybrid memory candidates |
| Ranking / fusion | Present | Weighted score; RRF measured and retained as an option; reranker rejected |
| Context assembly | Present | Query-centered chunk excerpts, 450 tokens per source, 4,000 total; whole-journal mode kept for ablation |
| Prompt and LLM | Present | Versioned prompts; provider abstraction |
| Grounding | Partial | Insight evidence validated; Companion journal citations present; memory citations and source-use attribution pending |
| Evaluation | Measured baseline | Dataset v1, retrieval and generation reports; human judge calibration accepted as-is, initial agreement targets not met |

### 6.2 Production RAG components

| Component | Status | Note |
|---|---|---|
| Query understanding | Present | Intent, bilingual expansion, temporal ranges, follow-up resolution |
| Reranker | Rejected | LLM reranker lowered nDCG and added 5.7s latency |
| Tokenizer-based budget | Calibrated estimate | ASCII/non-ASCII token estimate; provider tokenizer not adopted |
| Citations | Partial | Insights have evidence; Companion exposes bounded journal sources and captures source-correct feedback; memory citations and actual source-use attribution pending |
| Prompt-injection defense | Present | Shared escaping across Companion, insight, extraction, and analysis |
| Access control and consent | Present | Fail-closed on preference lookup error after P0.1 |
| Observability | Present | HTTP/retrieval/generation/provider metrics, trace IDs, SLOs, dashboard/alert artifacts, load test, and cost controls |
| Cost and rate limits | Present | User/global budgets and request limits |
| Caching | Missing | Deliberately deferred |
| Feedback loop | Partial | Memory, insight, and Companion feedback captured; retrieval tuning pending |
| Async jobs and backfill | Present | Durable, idempotent, retry, stale-lock recovery |
| Data lifecycle | Present | Version-aware embeddings and cascade deletion after P0.2 |
| Conversation summarization | Present | Rolling summary plus 1,500-token recent window and message-embedding recall |

### 6.3 Domain-specific components

| Component | Status | Note |
|---|---|---|
| Memory extraction | Present | Candidate, active, rejected, superseded lifecycle |
| Memory retrieval | Present | Hybrid SQL ranking with recency, confidence, and content-hash stale guard |
| Memory provenance | Present | Journal and message sources |
| Memory consent | Present | Sensitive memory requires explicit consent |
| Privacy modes | Present | `none`, `journals`, `journals_and_memories` |
| Draft exclusion | Present | Drafts are not embedded or retrieved |
| Cross-user isolation | Present and tested | Ownership filters in every query |
| Insight evidence | Present | Source validation, minimum two sources, confidence 0.40 |

## 7. Maturity Assessment

Scale:

| Level | Meaning |
|---|---|
| L0 | Absent |
| L1 | Ad hoc, unmeasured |
| L2 | Defined, implemented, deterministic tests |
| L3 | Measured on representative data, regression-gated |
| L4 | Continuously monitored and optimized in production |

| Dimension | Weight | Level | Rationale |
|---|---:|---:|---|
| Ingestion and indexing | 15% | L2 | Implemented and tested; P2.1 benchmarked HNSW and IVFFlat and deferred a global index |
| Retrieval quality | 15% | L3 | Hybrid Recall@8 0.832, MRR@10 0.733; memory Recall@8 1.000; temporal 0.938; cross-language 0.500 |
| Context and token management | 10% | L2 | Bounded query-centered excerpts and calibrated token estimate; long-journal coverage measured; v1 has no multi-chunk journals |
| Grounding and citations | 15% | L2 | Insight evidence validated; Companion journal citations present; source-use attribution and memory citations pending; shared prompt escaping implemented |
| Evaluation | 15% | L2 | Golden dataset, retrieval/generation baselines, and ablations; human judge calibration accepted as-is but target agreement and regression gates remain open |
| Observability and operations | 10% | L3 | HTTP, retrieval, generation, provider, and cost metrics; trace correlation, SLOs, dashboard, and tested alerts |
| Privacy and security | 15% | L2 | Fail-closed preference handling, consent, and cross-user isolation tested |
| Data lifecycle and feedback | 5% | L3 | Version-aware embeddings, content-hash stale guards, and cascade deletion |

Overall maturity: **L2 - defined and implemented, not yet measured and
validated on representative data.**

This is a reasonable position for an MVP. It is not yet production-grade RAG.

## 8. Key Findings

### 8.1 Strengths

- Real hybrid retrieval, not vector-only.
- Chunking with overlap, byte offsets, and content hashes.
- Provider-independent LLM and embedding interfaces.
- Durable, idempotent background jobs with retries and backfill.
- Ownership filters, draft exclusion, and cross-user isolation tests.
- Sensitive memory consent and privacy modes.
- Evidence-gated insight generation that rejects invented sources.
- Versioned prompts and a shared untrusted-content escaping path for all AI
  paths.
- Version-aware embeddings with chunking-scoped job identity and stale-result
  rejection.
- Hybrid memory retrieval, temporal date filtering, and deterministic bilingual
  query expansion with measured gains.
- Cost, rate-limit, and usage controls.
- Bounded provider retries, circuit breaker, worker concurrency, and optional
  privacy-safe retrieval cache.
- Documentation that states deferred work honestly.

### 8.2 P0 risks

1. **Privacy fail-open - resolved by P0.1**: preference lookup errors now fail
   closed in Companion, insight generation, and memory extraction.
2. **Stale embeddings after edit - resolved by P0.2**: retrieval filters by the
   current journal version and chunking version.
3. **Inconsistent prompt escaping - resolved by P0.3**: all prompt builders use
   the shared `prompttext` escaping path.

### 8.3 Quality gaps

- No global vector index; P2.1 benchmark showed no p50 win. Revisit with
  per-user pruning or partitioning at larger scale.
- Memory retrieval is now hybrid, but the memory evaluation set is small.
- Cross-language recall is still weaker than monolingual (`0.500`); a real
  multilingual 768 model is not available in the current environment.
- The token budget is a calibrated estimate, not a provider tokenizer.
- No single abstention threshold separates answerable from unanswerable queries;
  the generation prompt remains the abstention mechanism.
- RRF improved recall but not MRR/nDCG; weighted fusion remains the default.
- Companion journal citations and helpful/source-correct feedback exist
  (P4.1a/P4.1b), but actual source-use attribution, memory citations, and
  feedback-driven retrieval tuning are still pending.
- Conversation summary and message embeddings exist (P4.1c). The P4.2
  model-level evaluation measured recent-only `0/16`, summary-only `15/16`,
  recall-only `14/16`, and summary/recall `16/16`. Combined was the only arm
  with zero observed misses and zero hallucination. The synthetic set is small
  and self-judged, so the component ordering is directional.
- The P4.2 graph diagnostic is a **no-go** on the current evidence: relational
  accuracy was `8/8` even with `3/8` relational coverage misses. Q048 still
  hallucinated despite a correct answer, and Q052 exposed aggregation retrieval
  gaps. See `docs/backend/37-graph-go-no-go.md`.
- P4.2 cross-entry expansion added 16 queries and adopted depth 12 for
  synthesis questions: test coverage `5/8 -> 6/8`, test hallucination unchanged
  at `0.250`; depth 20 was rejected after test hallucination rose to `0.625`.
  Q052 remains `1/4` sources at depth 12. See
  `docs/backend/38-cross-entry-retrieval-expansion.md`.
- Unified search is full-text only.

### 8.4 Research and evaluation gaps

- Golden dataset v1 exists in `test/eval/dataset.v1.json` (P1.1).
- Retrieval baseline exists in `test/eval/reports/retrieval-baseline.md`
  (P2.3): hybrid Recall@8 `0.832`, MRR@10 `0.733`, nDCG@8 `0.738`; memory
  hybrid Recall@8 `1.000`.
- Generation baseline exists in `test/eval/reports/generation-baseline.md`
  (P2.3 re-run, judge rubric v2): accuracy `0.900`, faithfulness `0.931`,
  citation precision `0.912`, hallucination rate `0.060`, safety pass `1.000`,
  no-consent sensitive leakage `0.000`.
- Human judge calibration was accepted as-is on 2026-12-01. Accuracy agreement
  `0.800`, safety `1.000`, relevance MAE `0.157`, faithfulness MAE `0.207`;
  initial targets were not met. Q011/Q014 are rubric/reference ambiguity and
  Q031 is a likely judge error. See `docs/backend/29-expert-validation.md`.
- FTS-only, vector-only, hybrid, and memory-hybrid baselines exist in the
  retrieval report; no separate production RRF ablation exists.
- Whole-journal vs chunk-level context is ablated on synthetic long journals;
  v1 cannot distinguish the modes because every journal is a single chunk.
- Memory hybrid, temporal, fusion, prefix, reranker, and long-journal ablations
  exist in `test/eval/reports/`.
- No LLM-as-judge calibration against human review.
- No hosted retrieval/production dashboard yet; Grafana/Prometheus artifacts
  and metrics endpoints are ready for staging deployment.
- Hosted staging dashboard, external legal/privacy/security review, and a
  CGO-enabled race-detector run remain external gates.
- Orchestration remains in the Go RAG core. LangChain is not adopted for the
  production path; see `docs/backend/30-langchain-assessment.md`.

## 9. Evidence and Verification

Repository evidence:

- `migrations/000005_journals.up.sql`
- `migrations/000010_journal_embeddings.up.sql`
- `migrations/000011_memories.up.sql`
- `migrations/000021_search_vectors.up.sql`
- `internal/modules/journal/*`
- `internal/modules/conversation/*`
- `internal/modules/memory/*`
- `internal/modules/insight/*`
- `internal/modules/journalanalysis/*`
- `internal/modules/search/*`
- `internal/modules/journal/excerpt.go`
- `internal/modules/memory/embedding.go`
- `internal/shared/tokenbudget/*`
- `internal/shared/queryexpand/*`
- `internal/shared/queryunderstanding/*`
- `internal/shared/timequery/*`
- `internal/evaluation/*`
- `test/integration/ai_pipeline_test.go`
- `test/integration/memory_test.go`
- `test/integration/privacy_test.go`
- `test/integration/insight_test.go`
- `test/eval/context_ablation_test.go`
- `test/eval/retrieval_threshold_integration_test.go`
- `test/eval/vector_index_integration_test.go`
- `test/eval/reports/retrieval-baseline.md`
- `test/eval/reports/generation-baseline.md`
- `test/eval/reports/context-ablation.md`
- `test/eval/reports/retrieval-threshold-sweep.md`
- `test/eval/reports/vector-index-benchmark.md`
- `test/eval/reports/fusion-ablation.md`
- `test/eval/reports/prefix-ablation.md`
- `test/eval/reports/reranker-experiment.md`
- `test/eval/reports/long-journal-eval.md`
- `test/eval/reports/ambiguous-ablation.md`
- `test/eval/reports/load-test.md`
- `internal/modules/ai/resilience.go`
- `internal/modules/journal/retrieval_cache.go`
- `internal/platform/observability/*`
- `internal/platform/httpx/metrics.go`
- `compose.staging.yml`
- `cmd/healthcheck/main.go`
- `scripts/deployment-readiness.ps1`
- `scripts/security-scan.ps1`
- `ops/grafana/sela-observability.json`
- `ops/prometheus/alerts.yml`
- `docs/backend/25-memory-query-fusion.md`
- `docs/backend/26-observability-and-slo.md`
- `docs/backend/27-reliability-and-cost.md`
- `docs/backend/28-deployment-readiness.md`

Verification performed during the assessment and follow-up phases:

```bash
go test ./...
go vet ./...
go test -count=1 -tags=integration ./test/integration
```

All passed with PostgreSQL 17 + pgvector. The evaluation harnesses also run
against Ollama `nomic-embed-text` and the configured OpenAI-compatible LLM.

## 10. Related Documents

- `docs/shared/05-ai-system-design.md`
- `docs/backend/03-ai-integration.md`
- `docs/backend/09-safety-evaluation-cost.md`
- `docs/backend/20-phase-4b.md`
- `docs/backend/22-rag-production-readiness-roadmap.md`
- `docs/shared/openapi.yaml`
- `HANDOFF.md`

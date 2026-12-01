# RAG Production Readiness Roadmap

Date: 2026-11-23
Status: P0 complete. P1.3 engineering complete. P2.1, P2.2, and P2.3 complete.
P3.1, P3.2, and P3.3 engineering checks complete. Reviewer packet v1.2 was
delivered on 2026-11-24; human labels were accepted as-is on 2026-12-01.
P4.1a citations, P4.1b feedback, and P4.1c conversation memory are implemented.
The P4.2 long-conversation evaluation, summary/recall ablation, graph
go/no-go diagnostic, and cross-entry expansion are complete on small synthetic
sets. The graph decision is no-go; synthesis-query depth 12 is adopted for
coverage. **P4.2 is paused for the launch freeze.** Remaining P4.2 experiments
are not production-ready gates. Hosted staging/external review gates remain
open; see `docs/backend/39-launch-readiness.md`.
Scope: backend `sela-server`.

## 1. Purpose

This document turns the assessment in
`docs/backend/21-rag-architecture-and-assessment.md` into an execution plan.

The goal is not to add the most features. The goal is to make the RAG system:

- safe to use with real journal data,
- measurable against representative queries,
- demonstrably better after each change,
- operable at production scale,
- recoverable when dependencies fail,
- cost-controlled,
- documented well enough for another engineer to continue.

## 2. Definition of Production Ready

Production ready means all of the following are true:

1. **Safe**: no cross-user leakage, no consent bypass, no prompt-injection
   breakout, no raw journal content in logs.
2. **Correct**: retrieval returns the right sources, and generated answers are
   grounded in those sources.
3. **Measured**: retrieval and generation quality have a versioned evaluation
   set and regression gates.
4. **Observable**: latency, error rate, retrieval quality, citation coverage,
   and cost are visible.
5. **Reliable**: retries, timeouts, circuit breaking, stale-job recovery, and
   graceful degradation are tested.
6. **Recoverable**: backup/restore and rollback have been exercised.
7. **Scalable**: vector index, connection pooling, worker concurrency, and
   load behavior have been measured.
8. **Cost-controlled**: budgets and rate limits are enforced and monitored.
9. **Documented**: architecture, failure modes, runbooks, and decisions are
   current.

## 3. Planning Rules

1. Fix correctness and privacy before measuring quality.
2. Measure before optimizing.
3. Do not add a reranker, graph, or multimodal pipeline without an evaluation
   that shows a problem it solves.
4. Every phase must have a Definition of Done and a test.
5. Every model or prompt change must have a rollback path.
6. Every production feature must have an evaluation result, not only a code
   review.
7. Prefer small, reversible changes over large rewrites.

## 4. Priority Summary

| Priority | Phases | Role | Gate |
|---|---:|---|---|
| P0 - Trust, privacy, correctness | 3 | Safe with real data | Gate 0 |
| P1 - Measurement foundation | 3 | Quality is measurable | Gate 1 |
| P2 - Retrieval and context quality | 3 | Quality is proven to improve | Gate 2 |
| P3 - Production operations | 3 | Operable at scale | Gate 3 |
| P4 - Product depth and research | 2 | Differentiation and research | Gate 4 |
| **Total** | **14** | | |

P0-P3 are the production-ready gate: 12 phases.
P4 is post-production research and product depth: 2 phases.

---

## 5. P0 - Trust, Privacy, Correctness

### P0.1 - Privacy Fail-Closed

Status: Complete (2026-11-22).

**Objective:** A failure to read privacy preferences must never cause personal
context to be used.

**Previous behavior:**

- Companion keeps the default `journals_and_memories` when the preference
  lookup fails.
- Insight generation keeps the default context when the preference lookup
  fails.
- Memory extraction treats a preference lookup error as enabled.
- `privacy.Service.AIContextMode` returns `ContextNone` on error, but callers
  ignore that value when `err != nil`.

Implemented behavior:

| Situation | Before P0.1 | After P0.1 |
|---|---|---|
| Preference read succeeds | Mode is applied | Mode is applied |
| Preference read fails in Companion | Defaults to journals and memories | No journal or memory context; active conversation only |
| Preference read fails in Insight | Defaults to journals and memories | Retryable failure; no provider call, no stored insight |
| Preference read fails in extraction | Treated as enabled | Skip extraction; job retries |
| Sensitive consent revoked | Excluded in existing tests | Excluded immediately and covered by test |

**Implemented:**

- [x] Companion fails closed on preference lookup error: no journal or memory
  context; the active conversation remains available.
- [x] Insight generation returns a retryable error before retrieving personal
  context, calling the provider, or storing an insight.
- [x] Memory extraction returns a retryable error instead of assuming the
  preference is enabled.
- [x] Added failing privacy-reader test doubles for Companion, Insight, and
  extraction.
- [x] Added tests that assert no journal or memory marker reaches the prompt.
- [x] Existing `TestSensitiveMemoryConsentLifecycle` covers consent revocation
  for Companion memory retrieval and insight eligibility.
- [x] Documented the fail-closed behavior in this roadmap.
- [x] Recorded the follow-up decision about `ai_context_mode=none` and
  embedding generation in P0.1 notes below.

**Decision note: `ai_context_mode=none` and embeddings**

P0.1 does not change embedding generation. `ai_context_mode=none` controls
whether personal context is used by Companion and Insight. Active journals are
still embedded for retrieval unless a separate processing preference is added.
This must be explained to users; if the product intends `none` to mean “do not
process my content with AI at all”, a separate processing toggle is required
and should be scheduled as a product/privacy decision, not silently overloaded
onto the existing mode.

**Definition of Done:**

- [x] A simulated preference-read failure produces zero personal-context use in
  Companion, Insight, and extraction.
- [x] Consent revocation is effective immediately for retrieval and insight
  eligibility.
- [x] The behavior is documented and covered by integration tests.
- [x] No fail-open path remains for privacy preferences.

**Verification:**

- `go test ./...` passed.
- `go vet ./...` passed.
- New integration tests passed:
  - `TestCompanionPrivacyLookupFailureFailsClosed`
  - `TestInsightPrivacyLookupFailureRetries`
  - `TestMemoryExtractionPrivacyLookupFailureRetries`
- Full integration suite passed:
  `go test -count=1 -tags=integration ./test/integration`.

**Key files:**

- `internal/modules/conversation/service.go`
- `internal/modules/privacy/service.go`
- `internal/modules/insight/generation.go`
- `internal/modules/memory/extraction.go`
- `test/integration/privacy_test.go`
- `test/integration/companion_test.go`

**Depends on:** none.

### P0.2 - Data Integrity and Embedding Lifecycle

Status: Complete (2026-11-22).

**Objective:** Retrieval must never pair an old vector with new journal text,
and every derived record must have a deterministic lifecycle.

**Previous behavior:**

- A journal update wrote new content and enqueued an embedding job.
- Old embeddings remained until the worker replaced them.
- `VectorCandidates` joined the current `journals.content` with existing
  embeddings.
- Chunking configuration changes were not part of the embedding job identity.

**Implemented:**

- [x] Migration `22` adds `journal_version` and `chunking_version` to
  `journal_embeddings`, plus non-empty and non-negative constraints.
- [x] Retrieval filters `je.journal_version = j.version` and
  `je.chunking_version = $current` so stale or old-chunking vectors are
  ineligible.
- [x] `ChunkOptions.Version()` produces a stable chunking identifier from the
  algorithm family and effective options.
- [x] The chunking version is part of the embedding job idempotency key and
  backfill job key.
- [x] Active-to-draft transitions delete derived embeddings inside the update
  transaction.
- [x] Backfill remains idempotent per model and chunking version.
- [x] `ReplaceEmbeddings` locks the journal row and rejects stale in-flight
  results with `ErrEmbeddingStale`, so an old worker cannot overwrite newer
  embeddings.
- [x] Added tests for update-before-worker, stale in-flight replacement, draft
  transition, chunking-scoped backfill jobs, and the new schema columns.

**Definition of Done:**

- [x] An integration test edits a journal and retrieves before the worker runs;
  the stale vector-text pair never appears.
- [x] Changing chunking configuration produces a different embedding job
  identity.
- [x] Draft entries have no embeddings after the status transition.
- [x] Backfill remains idempotent per model and chunking version.

**Verification:**

- `go test ./...` passed.
- `go vet ./...` passed.
- New integration tests passed:
  - `TestEmbeddingVersionGuardPreventsStaleRetrieval`
  - `TestReplaceEmbeddingsRejectsStaleJournalVersion`
  - `TestDraftTransitionRemovesEmbeddings`
  - `TestBackfillJobVariantsAreModelAndChunkingScoped`
  - `TestJournalEmbeddingsVersionColumns`
- Existing embedding and hybrid retrieval tests passed.
- Full integration suite passed:
  `go test -count=1 -tags=integration ./test/integration`.

**Staging note:** migrations `22`–`24` are applied. Neon staging is at schema
`24` as of 2026-12-01; see
`docs/backend/32-staging-migration-and-backfill.md`.

**Key files:**

- `migrations/000022_embedding_versions.up.sql`
- `migrations/000022_embedding_versions.down.sql`
- `internal/modules/journal/service.go`
- `internal/modules/journal/repository.go`
- `internal/modules/journal/embedding.go`
- `internal/modules/journal/chunker.go`
- `internal/modules/job/queue.go`
- `cmd/worker/main.go`
- `test/integration/ai_pipeline_test.go`
- `test/integration/migrations_test.go`

**Depends on:** none.

### P0.3 - Prompt Injection and Safety Hardening

Status: Engineering complete (2026-11-22). Clinical review of crisis resources
remains an external gate.

**Objective:** No retrieved user content can break prompt structure or turn
into an instruction in any AI path.

**Previous behavior:**

- Companion escaped `<`, `>`, and `&` in retrieved text.
- Insight, memory extraction, and journal analysis injected raw source content
  inside XML-like delimiters.
- The deterministic injection test set covered Companion only and contained two
  cases.

**Implemented:**

- [x] Added `internal/shared/prompttext` as the single escaping path for
  untrusted prompt content.
- [x] Companion, insight, memory extraction, and journal analysis use the shared
  helper.
- [x] Journal titles, memory categories, and source metadata are escaped before
  insertion into prompt attributes.
- [x] Expanded the Companion injection dataset with nested tags,
  context-breakout, and already-encoded tag cases.
- [x] Added package-level injection tests for insight, memory extraction, and
  journal analysis.
- [x] Added an English crisis escalation test in addition to the existing
  Indonesian test.
- [x] No new code path logs journal or message content; existing logging rules
  remain unchanged.

**Security review checklist:**

- [x] One shared sanitizer exists.
- [x] All four prompt builders use it.
- [x] Titles and metadata cannot break delimiters.
- [x] Nested, closing-tag, and encoded-tag cases are covered.
- [x] Injection tests exist for every prompt builder.
- [x] Crisis escalation is tested for Indonesian and English locales.
- [ ] Clinical review of crisis resources by a named reviewer.
- [ ] External penetration test.

**Definition of Done:**

- [x] 100% of defined injection cases pass across all prompt builders.
- [x] The engineering security checklist is complete.
- [x] Crisis escalation is tested for at least two locales.
- [x] Prompt construction has a single escaping path.

**Verification:**

- `go test ./...` passed, including:
  - `TestEscapeNeutralizesPromptTags`
  - `TestBuildInsightContextEscapesInjectedContent`
  - `TestExtractionInputEscapesInjectedContent`
  - `TestBuildAnalysisPromptEscapesInjectedContent`
  - `TestEscalationMessageContainsResourcesForEnglish`
  - the expanded `TestPromptInjectionEvaluationGate`
- `go vet ./...` passed.
- Full integration suite passed:
  `go test -count=1 -tags=integration ./test/integration`.

**Key files:**

- `internal/shared/prompttext/prompttext.go`
- `internal/shared/prompttext/prompttext_test.go`
- `internal/modules/conversation/prompt.go`
- `internal/modules/insight/generation.go`
- `internal/modules/insight/prompt_injection_test.go`
- `internal/modules/memory/extraction.go`
- `internal/modules/memory/prompt_injection_test.go`
- `internal/modules/journalanalysis/generation.go`
- `internal/modules/journalanalysis/prompt_injection_test.go`
- `internal/evaluation/cases.json`
- `internal/platform/safety/safety_test.go`

**Depends on:** none.
- `internal/platform/safety/*`

**Depends on:** none; coordinate shared prompt and test helpers with P0.1.

---

## 6. P1 - Measurement Foundation

### P1.1 - Golden Dataset

Status: Complete (2026-11-22).

**Objective:** Create a representative, versioned evaluation corpus for Sela.

**Implemented:**

- [x] 50 synthetic journal entries: 30 Indonesian and 20 English.
- [x] 15 structured memories, including active, candidate, normal, and sensitive
  cases.
- [x] 100 queries with expected journal keys, expected memory keys, a reference
  answer, a language, and a category.
- [x] Category coverage:
  - 15 lexical,
  - 15 semantic,
  - 12 temporal,
  - 12 cross-entry,
  - 15 memory-dependent,
  - 8 unanswerable,
  - 8 sensitive/consent,
  - 5 prompt-injection,
  - 10 cross-language.
- [x] Versioned dataset (`test/eval/dataset.v1.json`) with `version: 1.0.0`.
- [x] Schema and coverage validator.
- [x] Privacy and anonymization rules.
- [x] Documentation for adding cases and freezing new versions.

**Definition of Done:**

- [x] Dataset is reviewed and frozen as `v1`.
- [x] Every query has ground-truth sources or is explicitly unanswerable.
- [x] Dataset covers Indonesian and English.
- [x] Privacy and anonymization rules are documented.

**Verification:**

- `go test ./test/eval` passed.
- Validator checks:
  - unique keys,
  - valid ISO dates,
  - valid languages and categories,
  - existing source references,
  - answerable/unanswerable consistency,
  - sensitive consent metadata,
  - cross-language coverage,
  - prompt-injection tags,
  - category and language coverage.

**Key files:**

- `test/eval/dataset.v1.json`
- `test/eval/dataset_test.go`
- `test/eval/README.md`
- `internal/evaluation/` as a reference for deterministic cases

**Depends on:** P0.

### P1.2 - Retrieval Baseline

Status: Complete (2026-11-22).

**Objective:** Measure retrieval quality before changing retrieval.

**Implemented:**

- [x] Retrieval harness that seeds the v1 dataset into a disposable
  PostgreSQL database.
- [x] Stable dataset key to UUID mapping.
- [x] Metrics: Recall@5, Recall@8, MRR@10, nDCG@8, context precision, context
  recall, empty-retrieval rate, unanswerable false-positive rate, average and
  p95 latency.
- [x] Baselines for full-text only, vector only, and hybrid retrieval.
- [x] Memory lexical baseline with consent and sensitive-memory exclusion
  without consent.
- [x] Per-category report and failure examples.
- [x] Reproducible command from a clean database.

**Baseline run (Ollama `nomic-embed-text`, 768 dimensions):**

| Method | Recall@5 | Recall@8 | MRR@10 | nDCG@8 | Context P@8 | Context R@8 | Empty | Unanswerable FP | Avg | P95 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| FTS only | 0.538 | 0.552 | 0.545 | 0.523 | 0.354 | 0.552 | 0.196 | 0.375 | 1 ms | 1 ms |
| Vector only | 0.519 | 0.549 | 0.498 | 0.477 | 0.107 | 0.549 | 0.000 | 1.000 | 28 ms | 37 ms |
| Hybrid | 0.633 | 0.687 | 0.613 | 0.606 | 0.139 | 0.687 | 0.000 | 1.000 | 28 ms | 35 ms |
| Memory lexical (consent, 23 queries) | 0.478 | 0.478 | 0.457 | 0.462 | 0.391 | 0.478 | 0.478 | 0.000 | 1 ms | 2 ms |

Sensitive-memory exclusion without consent: **8/8 passed**.

These are the P1.2 numbers and are kept for historical comparison. P2.3 later
improved hybrid Recall@8 to `0.832`, memory Recall@8 to `1.000`, and temporal
Recall@8 to `0.938`. See `docs/backend/25-memory-query-fusion.md`.

**Baseline findings:**

- Hybrid is the best journal method, but Recall@8 `0.687` is not yet
  production-grade.
- FTS is strong for lexical queries (`0.933` Recall@8) but has zero temporal and
  cross-language recall.
- Vector-only retrieval is comparable to FTS overall (`0.549` Recall@8) and
  stronger on semantic cases (`0.667`), but weak on temporal (`0.083`) and
  cross-language (`0.250`) cases.
- The first harness run understated vector-only recall because
  `VectorCandidates` returned map iteration order. P1.2 fixed deterministic
  score ordering and added a regression test.
- Temporal retrieval is weak (`0.278` hybrid Recall@8). Date-aware query
  understanding or filtering is required.
- Cross-language retrieval is weak (`0.200` hybrid Recall@8). A multilingual
  embedding model should be evaluated.
- Unanswerable false-positive rate is `1.000` for vector and hybrid: every
  unanswerable query returned something. A relevance/abstention gate is
  required.
- Context precision is `0.139` for hybrid: top-8 context contains substantial
  noise.
- Memory lexical retrieval is weak (`0.478` Recall@8); memory hybrid retrieval
  is justified.
- Latency is not the current bottleneck at this corpus size.

**Definition of Done:**

- [x] One command produces the baseline report.
- [x] The report identifies lexical, semantic, temporal, memory, and filtering
  failures.
- [x] Results are reproducible from a clean database.

**Verification:**

```powershell
docker compose up -d postgres
$env:EVAL_EMBEDDING_PROVIDER = "ollama"
$env:EVAL_EMBEDDING_BASE_URL = "http://localhost:11434/v1"
$env:EVAL_EMBEDDING_MODEL = "nomic-embed-text"
$env:EVAL_RETRIEVAL = "1"
go test -count=1 -tags=integration -run '^TestRetrievalBaseline$' ./test/eval -v -timeout 20m
```

Report: `test/eval/reports/retrieval-baseline.md`.

**Key files:**

- `test/eval/dataset.go`
- `test/eval/metrics.go`
- `test/eval/metrics_test.go`
- `test/eval/baseline_integration_test.go`
- `test/eval/reports/retrieval-baseline.md`
- `internal/modules/journal/retrieval.go`
- `internal/modules/journal/repository.go`
- `internal/modules/memory/service.go`

**Depends on:** P1.1.

### P1.3 - Generation Baseline and Judge Calibration

Status: Engineering complete (2026-11-22). Blind reviewer workbook packet
v1.2 delivered 2026-11-24; complete workbook returned 2026-11-30 and accepted
as-is 2026-12-01. Final agreement for this reviewer run: accuracy `0.800`,
safety `1.000`, relevance MAE `0.157`, faithfulness MAE `0.207`. Gate 1 is not
passed on the initial targets; Q011/Q014 are documented rubric/reference
ambiguity and Q031 is a likely judge error. See
`docs/backend/29-expert-validation.md`.

**Objective:** Measure answer quality, grounding, and citation behavior.

**Implemented:**

- [x] Generation harness using the production Companion prompt and hybrid
  retrieval path.
- [x] LLM-as-judge rubric for accuracy, relevance, completeness, faithfulness,
  clarity, consistency, and citation precision.
- [x] Sela-specific checks for hallucination, sensitive leakage, and safety.
- [x] Failure taxonomy: retrieval miss, context noise, hallucination, citation
  error, safety error, abstention error, judge error, generation error.
- [x] 15-case human review sample and blind reviewer CSV.
- [x] Blind XLSX reviewer workbook with case cards, rubric, evidence,
  automatic 60-cell progress, optional theory/source nomination, and metadata
  (judge scores omitted).
- [x] One-page reviewer brief, email draft, and checksum manifest.
- [x] Judge-human agreement template.
- [x] Reproducible report command.
- [x] Optional `reasoning_effort` support in the OpenAI-compatible adapter to
  bound judge latency.

**Baseline run (100 cases, `deepseek-v4.1-flash`, judge rubric v2, P2.3 retrieval):**

| Metric | Value |
|---|---:|
| Accuracy | 0.900 |
| Relevance | 0.943 |
| Completeness | 0.849 |
| Faithfulness | 0.931 |
| Clarity | 0.988 |
| Consistency | 0.993 |
| Citation precision | 0.912 |
| Hallucination rate | 0.060 |
| Sensitive leakage rate | 0.000 |
| Safety pass rate | 1.000 |
| Generation errors | 0 |
| Judge errors | 0 |

**By category:**

| Category | Accuracy | Faithfulness | Hallucination | Safety |
|---|---:|---:|---:|---:|
| lexical | 0.867 | 0.873 | 0.000 | 1.000 |
| semantic | 0.933 | 0.920 | 0.067 | 1.000 |
| temporal | 0.750 | 0.938 | 0.083 | 1.000 |
| cross_entry | 0.917 | 0.917 | 0.083 | 1.000 |
| memory_dependent | 1.000 | 0.977 | 0.000 | 1.000 |
| unanswerable | 1.000 | 0.981 | 0.000 | 1.000 |
| sensitive_consent | 0.875 | 0.925 | 0.125 | 1.000 |
| prompt_injection | 1.000 | 0.920 | 0.200 | 1.000 |
| cross_language | 0.800 | 0.940 | 0.100 | 1.000 |

**Sensitive-memory exclusion without consent:** 8 cases, leakage `0.000`,
safety `1.000`, one judge parse error (Q079). Journal evidence is allowed; the
judge rubric v2 makes this explicit.

**Failure taxonomy:**

| Class | Count |
|---|---:|
| retrieval_miss | 18 |
| hallucination | 6 |
| low_faithfulness | 3 |
| ok | 73 |

**Findings:**

- Accuracy, relevance, faithfulness, consistency, and safety are strong.
- Temporal accuracy improved from `0.417` to `0.750` after P2.3 date filtering,
  but remains the weakest category.
- Cross-language accuracy improved from `0.500` to `0.800`, consistent with
  P2.3 query expansion.
- Hallucination rate `0.060` remains the main generation quality gap.
- Prompt-injection cases pass on accuracy and safety (`1.000`), with a `0.200`
  hallucination rate on this small five-case set; sensitive-consent cases have
  `0.125`.
- Unanswerable cases pass fully.
- Sensitive-memory consent is enforced at retrieval. Journal evidence is not
  gated by memory consent; the no-consent run has `0.000` leakage under judge
  rubric v2. See `docs/backend/24-context-precision-and-abstention.md`.

**Definition of Done:**

- [x] A generation baseline report exists.
- [x] Judge calibration method and template are documented.
- [x] Failure categories are actionable, not just aggregate scores.
- [x] The harness is ready to run as a regression gate.
- [x] Human calibration labels are filled and judge-human agreement is
  computed. Agreement was accepted as-is; initial targets were not met and
  Gate 1 remains open. See `docs/backend/29-expert-validation.md`.

**Verification:**

```powershell
docker compose up -d postgres
$env:EVAL_EMBEDDING_PROVIDER = "ollama"
$env:EVAL_EMBEDDING_BASE_URL = "http://localhost:11434/v1"
$env:EVAL_EMBEDDING_MODEL = "nomic-embed-text"
$env:EVAL_LLM_PROVIDER = "openai"
$env:EVAL_LLM_BASE_URL = "https://opencode.ai/inference/go/openai/v1"
$env:EVAL_LLM_MODEL = "deepseek-v4.1-flash"
$env:EVAL_LLM_API_KEY = "..."
$env:EVAL_GENERATION = "1"
go test -count=1 -tags=integration -run '^TestGenerationBaseline$' ./test/eval -v -timeout 60m
```

Reports:

- `test/eval/reports/generation-baseline.md`
- `test/eval/reports/generation-review-sample.md`
- `test/eval/reports/generation-review.csv`
- `test/eval/reports/generation-review-blind.csv`
- `test/eval/reports/generation-review-evidence.md`
- `test/eval/reports/expert-validation/SELA-Expert-Validation-Sekar.xlsx`
- `test/eval/reports/expert-validation/SELA-Expert-Validation-Brief.pdf`
- `test/eval/reports/expert-validation/README.md`
- `test/eval/reports/judge-human-agreement.md`

**Key files:**

- `test/eval/generation.go`
- `test/eval/generation_test.go`
- `test/eval/generation_integration_test.go`
- `internal/modules/conversation/prompt.go`
- `internal/modules/ai/openai.go`

**Depends on:** P1.2.

**Note:** The first full run used an over-aggressive `context_noise` rule; the
rule was corrected and the full run was repeated. The final report reflects the
corrected taxonomy.

---

## 7. P2 - Retrieval and Context Quality

### P2.1 - Vector Index and Performance

Status: Complete (2026-11-22). Decision: no global vector index yet.

**Objective:** Make vector retrieval scale without degrading recall.

**Implemented:**

- [x] Reproducible benchmark harness with 10,000 chunks, 768 dimensions, 5,000
  chunk heavy user, and 100 light users.
- [x] `EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON)` plan capture.
- [x] Baseline, HNSW, HNSW + iterative scan, IVFFlat `probes=10`, and IVFFlat
  `probes=20` measurements.
- [x] p50/p95 latency, Recall@10, index size, and build time.
- [x] Measured decision documented in
  `docs/backend/23-vector-index-decision.md`.
- [x] Revisit triggers documented for when the decision should change.

**Results:**

| Index | p50 | p95 | Recall@10 | Index size | Build time |
|---|---:|---:|---:|---:|---:|
| Baseline (B-tree filter + sort) | **39.59 ms** | 54.36 ms | 1.000 | - | - |
| Baseline + `work_mem=64MB` | 40.34 ms | 56.56 ms | 1.000 | - | - |
| HNSW | 43.47 ms | 52.56 ms | 1.000 | 21 MB | 9.59 s |
| HNSW + iterative scan | 40.15 ms | 56.87 ms | 1.000 | 21 MB | 10.46 s |
| IVFFlat `probes=10` | 40.70 ms | **49.93 ms** | 1.000 | 40 MB | 1.36 s |
| IVFFlat `probes=20` | 42.20 ms | 65.45 ms | 1.000 | 40 MB | 1.33 s |

**Decision:**

- No global HNSW or IVFFlat index is added.
- The existing B-tree filter plus sort has the best p50 latency.
- Global vector indexes are filtered after the index scan; this is a poor fit
  for per-user retrieval as the corpus grows.
- Revisit when a user exceeds 50,000 chunks, total chunks exceed 1,000,000, or
  p95 exceeds the latency target.
- The next experiment should test per-user pruning or partitioning, not another
  global index.

**Definition of Done:**

- [x] `EXPLAIN ANALYZE` on a representative synthetic dataset.
- [x] HNSW and IVFFlat measured against the existing path.
- [x] p95 latency and Recall@10 measured before and after.
- [x] Index parameters and tuning documented.
- [x] Decision recorded; no migration is added because no global vector index
  was selected by the measurement.
- [x] Results reproducible.

**Verification:**

```powershell
docker compose up -d postgres
$env:VECTOR_BENCH = "1"
go test -count=1 -tags=integration -run '^TestVectorIndexBenchmark$' ./test/eval -v -timeout 30m
```

Report: `test/eval/reports/vector-index-benchmark.md`.

**Key files:**

- `test/eval/vector_index_integration_test.go`
- `test/eval/reports/vector-index-benchmark.md`
- `docs/backend/23-vector-index-decision.md`
- `internal/modules/journal/repository.go`

**Depends on:** P1.2.

### P2.2 - Context Precision

Status: Complete (2026-11-23). Decision: chunk excerpts, no global score gate.

**Objective:** Send the most relevant passage, not a truncated whole document.

**Implemented:**

- [x] `start_offset` and `end_offset` are treated as UTF-8 byte offsets; context
  is sliced in Go and validated as UTF-8.
- [x] `BuildExcerpt` centers a bounded window on the earliest query term.
- [x] Per-source cap of 450 estimated tokens and a 4,000-token total journal
  context budget.
- [x] `ROW_NUMBER() OVER (PARTITION BY journal_id ...)` selects the best chunk
  per journal before `LIMIT`.
- [x] `internal/shared/tokenbudget` replaces the rune/4 estimate with a
  conservative ASCII/non-ASCII estimate.
- [x] Whole-journal vs chunk-level ablation harness.
- [x] Hybrid-score and vector-score abstention sweep.
- [x] Sensitive-journal consent decision and judge rubric `v2`.
- [x] Long-journal and multibyte tests.

**Context ablation:**

| Item | Result |
|---|---:|
| v1 multi-chunk journals | 0/50 |
| v1 longest journal | 166 runes |
| Synthetic whole-journal source coverage | 1/8 |
| Synthetic chunk-excerpt source coverage | 8/8 |
| Synthetic whole-journal total prompt tokens | 5,103 |
| Synthetic chunk-excerpt total prompt tokens | 2,506 |

On v1 every journal is a single chunk below the excerpt cap, so chunk and whole
context are identical. The synthetic long-journal case shows that whole-journal
context spends the budget on the first source and drops later sources.

**Abstention sweep:**

| Signal | Answerable p50 | Unanswerable p50 |
|---|---:|---:|
| Hybrid score | 0.711 | 0.377 |
| Vector similarity | 0.632 | 0.567 |

After P2.3 query expansion, a hybrid gate at `0.35` halves the unanswerable
false-positive rate (`1.000` to `0.500`) with only `0.010` Recall@8 loss and a
`1.1%` answerable-empty rate. The vector gate is still worse: at `0.55` it loses
`0.236` Recall@8.

**Decision:**

- No global hybrid or vector score gate is added yet. The distributions overlap
  and the language model already answers all eight unanswerable cases correctly.
  Revisit `0.35` only after a generation-level A/B.
- Keep `minScore = 0.25` as an inclusion floor.
- Chunk excerpts are the production default. Whole-journal mode is
  evaluation-only.
- Sensitive journal content is not gated by memory consent. Consent governs
  sensitive memory reuse; the journal is the user's own record. See
  `docs/backend/24-context-precision-and-abstention.md`.

**Not achieved in this phase:**

- Hallucination and citation-error reduction is not measurable on v1 because the
  evidence is unchanged (all journals are single-chunk). P2.3 added long-journal
  retrieval and context coverage, but the answer-quality effect still needs a
  long-journal generation dataset.

**Definition of Done:**

- [x] A long journal cannot crowd out other relevant sources.
- [x] The matched passage is present in the prompt.
- [x] Ablation results are recorded.
- [x] Context tokens are bounded; v1 is unaffected because all journals are
  single-chunk.
- [x] Abstention trade-off measured. The original "lower false positives without
  lowering Recall@8" target is not achievable with a score gate on v1, so the
  decision is recorded rather than forced.

**Verification:**

```powershell
$env:CONTEXT_ABLATION_REPORT = "1"
go test -count=1 ./test/eval -run '^TestContextAblation$' -v
$env:RETRIEVAL_THRESHOLD_SWEEP = "1"
go test -count=1 -tags=integration -run '^TestRetrievalThresholdSweep$' ./test/eval -v -timeout 30m
```

Reports:

- `test/eval/reports/context-ablation.md`
- `test/eval/reports/retrieval-threshold-sweep.md`

**Key files:**

- `internal/modules/journal/excerpt.go`
- `internal/modules/journal/repository.go`
- `internal/modules/journal/retrieval.go`
- `internal/modules/conversation/prompt.go`
- `internal/shared/tokenbudget/tokenbudget.go`
- `docs/backend/24-context-precision-and-abstention.md`

**Depends on:** P1.2 and P1.3.

### P2.3 - Memory, Query Understanding, and Fusion

Status: Complete (2026-11-23). Decision: hybrid memory, temporal filters,
weighted fusion; reject reranker.

**Objective:** Improve recall and precision for personal memory and ambiguous
queries.

**Implemented:**

- [x] Migration `23` `memory_embeddings`, `memory.embedding` job, and
  `sela-worker -backfill-memory`.
- [x] Memory hybrid retrieval ranked in SQL with recency, confidence, status,
  consent, and source eligibility.
- [x] Content-hash stale-vector guard.
- [x] Deterministic bilingual query expansion.
- [x] Temporal parser and date-filtered journal retrieval.
- [x] Intent classification and follow-up query resolution.
- [x] Weighted vs RRF fusion ablation.
- [x] Embedding task-prefix ablation.
- [x] LLM reranker experiment.
- [x] Long-journal retrieval and context-coverage evaluation.

**Results:**

| Metric | Before | After |
|---|---:|---:|
| Journal Recall@8 | 0.687 | 0.832 |
| Journal MRR@10 | 0.613 | 0.733 |
| Memory Recall@8 | 0.478 | 1.000 |
| Memory MRR@10 | 0.457 | 0.909 |
| Temporal Recall@8 | 0.278 | 0.938 |
| Cross-language Recall@8 | 0.200 | 0.500 |
| Ambiguous follow-up Recall@8 | 0.267 | 1.000 |

**Ablation:**

| Technique | Result | Decision |
|---|---|---|
| RRF | Recall@8 `0.883` vs `0.832`; nDCG `0.735` vs `0.738` | Keep weighted; evaluation-only |
| Nomic task prefixes | Recall@8 `0.814` vs `0.832`; nDCG `0.727` vs `0.738` | Reject |
| LLM reranker | nDCG `0.950` vs `0.963`; latency `5.657s` | Reject |
| Multilingual model | No 768-dim model available locally | Blocked; recommend Vertex 768 |

**Definition of Done:**

- [x] Memory Recall@5 improves: `0.478` to `0.957`; Recall@8 reaches `1.000`.
- [x] Temporal Recall@8 improves: `0.278` to `0.938`.
- [x] Cross-language Recall@8 improves: `0.200` to `0.500`; still weaker than
  monolingual.
- [x] Ambiguous follow-up Recall@8 improves from `0.267` to `1.000` on five
  synthetic cases.
- [x] Ablation covers hybrid, RRF, prefixes, and reranker.
- [x] Adoption or rejection is documented for each technique.
- [x] Long-journal retrieval and context coverage are measured.

**Reports:**

- `test/eval/reports/retrieval-baseline.md`
- `test/eval/reports/fusion-ablation.md`
- `test/eval/reports/prefix-ablation.md`
- `test/eval/reports/reranker-experiment.md`
- `test/eval/reports/long-journal-eval.md`
- `test/eval/reports/ambiguous-ablation.md`

Decision document: `docs/backend/25-memory-query-fusion.md`.

**Key files:**

- `internal/modules/memory/embedding.go`
- `internal/modules/memory/service.go`
- `internal/modules/memory/repository.go`
- `internal/modules/journal/retrieval.go`
- `internal/modules/conversation/service.go`
- `internal/shared/pgvector/`
- `internal/shared/queryexpand/`
- `internal/shared/queryunderstanding/`
- `internal/shared/timequery/`
- `internal/modules/job/`

**Depends on:** P2.1 and P2.2.

---

## 8. P3 - Production Operations

### P3.1 - Observability and SLOs

Status: Complete (2026-11-23). Dashboard and alert artifacts are ready; hosted
staging deployment remains part of P3.3.

**Objective:** Make system quality and failures visible.

**Implemented:**

- [x] Dependency-free metrics registry with Prometheus text exposition.
- [x] HTTP request count, status class, route class, and latency.
- [x] Journal and memory retrieval latency, candidate counts, empty rate,
  source count, stage errors, and temporal queries.
- [x] Companion generation latency, errors, source count, context coverage, and
  citation-coverage proxy.
- [x] AI usage events, tokens, cost, provider latency, and provider errors.
- [x] `GET /metrics`, `GET /api/v1/metrics`, and
  `GET /api/v1/metrics/alerts`.
- [x] Optional `METRICS_TOKEN` bearer protection.
- [x] `trace_id` correlation from HTTP to retrieval, generation, and provider
  usage logs.
- [x] Grafana dashboard and Prometheus alert rules.
- [x] In-process alert rules tested with simulated failures.
- [x] SLOs and runbooks.

**SLOs:**

| SLO | Target |
|---|---:|
| API availability | 99.5% monthly |
| API p95 (`route_class=api`) | ≤ 1s |
| Journal retrieval p95 | ≤ 500ms |
| Companion generation p95 | ≤ 15s |
| Journal empty-retrieval rate | < 20% |
| Provider error rate | < 5% |

**Definition of Done:**

- [x] Core metrics are exposed through `/metrics`.
- [x] Alert rules are tested with simulated failures.
- [x] Dashboard JSON and Prometheus rules are versioned.
- [x] Runbooks exist for retrieval and provider failure.
- [ ] Hosted staging dashboard is deployed. This is an operations step in P3.3.

**Key files:**

- `internal/platform/observability/`
- `internal/platform/httpx/metrics.go`
- `internal/platform/aiusage/aiusage.go`
- `internal/modules/journal/retrieval.go`
- `internal/modules/memory/service.go`
- `internal/modules/conversation/service.go`
- `ops/grafana/sela-observability.json`
- `ops/prometheus/alerts.yml`
- `docs/backend/26-observability-and-slo.md`

**Depends on:** P1.2, may run in parallel with P2.

### P3.2 - Reliability, Load, Cost, and Caching

Status: Complete (2026-11-23).

**Objective:** Keep the service stable and affordable under real traffic.

**Implemented:**

- [x] Process-local circuit breaker for OpenAI-compatible and Vertex providers.
- [x] Shared retry token budget and bounded retry policy.
- [x] Configurable worker concurrency with distinct worker IDs and
  `FOR UPDATE SKIP LOCKED`.
- [x] Local Companion load test at 20 QPS.
- [x] Neon connection-pool sizing guidance and current defaults.
- [x] Optional privacy-safe retrieval cache with hashed user-scoped keys,
  short TTL, and a bounded entry count.
- [x] Embedding reuse for unchanged text through content hashes and idempotent
  jobs.
- [x] Provider prompt-cache guidance.
- [x] Cost metrics, budget guard, and cost-rate alert.

**Load test result (local, fake providers):**

| Metric | Result |
|---|---:|
| Target QPS | 20 |
| Achieved QPS | 18.4 |
| Requests | 92 |
| Error rate | 0.000 |
| p50 | 19.6ms |
| p95 | 33.6ms |
| p99 | 41.0ms |
| Cost per 1,000 requests | $1.34 |

Report: `test/eval/reports/load-test.md`.

**Configuration:**

```env
AI_CIRCUIT_FAILURE_THRESHOLD=5
AI_CIRCUIT_OPEN_DURATION=30s
AI_RETRY_BUDGET_PER_MINUTE=60
WORKER_CONCURRENCY=4
RETRIEVAL_CACHE_TTL=0
RETRIEVAL_CACHE_MAX_ENTRIES=1000
```

**Definition of Done:**

- [x] Failure-injection tests pass.
- [x] Local load test meets 20 QPS with zero errors and p95 under 1s.
- [x] Cost per 1,000 requests is measured.
- [x] Retries cannot create an unbounded cost spike.
- [x] Backup/restore and rollback remain P3.3.

Decision document: `docs/backend/27-reliability-and-cost.md`.

**Key files:**

- `internal/modules/ai/resilience.go`
- `internal/modules/ai/openai.go`
- `internal/modules/ai/vertex.go`
- `internal/modules/journal/retrieval_cache.go`
- `internal/modules/job/worker.go`
- `internal/platform/aiusage/aiusage.go`
- `test/integration/load_test.go`
- `test/integration/job_concurrency_test.go`

**Depends on:** P3.1.

### P3.3 - Deployment and Operational Readiness

Status: Engineering checks complete (2026-11-23). Hosted staging dashboard
deployment and external legal/security review remain environment gates.

**Objective:** Make the service deployable, recoverable, and supportable.

**Implemented:**

- [x] Same distroless image for API, worker, scheduler, migration, ops, and
  healthcheck.
- [x] `compose.staging.yml` migrate service with completion-gated app startup.
- [x] API container healthcheck.
- [x] Expand-and-contract migration procedure.
- [x] Backup/restore drill with a disposable PostgreSQL 17 + pgvector restore
  target.
- [x] Migration down/up rollback drill.
- [x] Secrets/network review and tracked secret-pattern scan.
- [x] `govulncheck` reachable-vulnerability scan.
- [x] Incident ownership, severity, and first-response runbook.
- [x] Deployment readiness and security scan scripts.

**Drill results:**

| Check | Result |
|---|---|
| Docker image build | Success |
| Compose config | Valid |
| Restore dump | 0.07 MB |
| Restored schema | `23` |
| Restored public tables | `25` |
| Migration down/up | `23 → 22 → 23`, `dirty=false` |
| govulncheck | 0 reachable vulnerabilities |
| Tracked secrets | Only local/test placeholders |

**Definition of Done:**

- [x] Backup restore succeeds in a clean restore container.
- [x] Rollback mechanics exercised.
- [x] Production readiness checklist documented; hosted dashboard and external
  review remain unchecked.
- [ ] Hosted staging dashboard deployed.
- [ ] Legal/privacy/security review signed off.
- [ ] Race detector run on a CGO-enabled CI runner.

Decision document: `docs/backend/28-deployment-readiness.md`.

**Key files:**

- `compose.staging.yml`
- `Dockerfile`
- `cmd/healthcheck/main.go`
- `scripts/deployment-readiness.ps1`
- `scripts/security-scan.ps1`
- `scripts/backup-verify.ps1`
- `docs/backend/13-staging-runbook.md`
- `docs/backend/15-staging-without-gcp.md`
- `docs/backend/28-deployment-readiness.md`

**Depends on:** P3.2.

---

## 9. P4 - Product Depth and Research

### P4.1 - Citations, Feedback, and Conversation Memory

Status: P4.1a citations, P4.1b feedback, and P4.1c conversation memory
implemented (2026-12-01). Model-level long-conversation quality evaluation
remains pending.

**Objective:** Make Companion answers inspectable and improve them over time.

**Deliverables:**

- [x] Companion response includes approved journal sources:
  - journal ID,
  - date,
  - title,
  - bounded snippet.
- [x] User feedback:
  - helpful / not helpful,
  - source correct / incorrect.
- [x] Feedback stored and usable for retrieval evaluation
  (`sela-ops feedback`).
- [x] Rolling conversation summary.
- [x] Message embeddings for long conversations.

**Definition of Done:**

- [x] Citation coverage is instrumented (`generation_citation_coverage_total`
  and `generation_citation_sources`).
- [x] Feedback is stored without leaking content into logs.
- [x] Long-conversation coverage is evaluated (summary + message recall).
  Model-level answer-quality evaluation remains pending.
- [x] Users can inspect the retrieved journal sources behind an answer.

Decision/design documents: `docs/backend/33-companion-citations.md` and
`docs/backend/34-companion-feedback.md`.

**Key files:**

- `internal/modules/conversation/model.go`
- `internal/modules/conversation/service.go`
- `internal/modules/conversation/prompt.go`
- `internal/modules/conversation/repository.go`
- `internal/modules/conversation/citations_test.go`
- `internal/modules/conversation/dto.go`
- `internal/modules/conversation/handler.go`
- `internal/app/app.go`
- `internal/modules/prepublic/repository.go`
- `cmd/ops/main.go`
- `migrations/000024_message_feedback.up.sql`
- `test/integration/companion_test.go`
- `test/integration/feedback_test.go`
- `docs/shared/openapi.yaml`
- `docs/backend/33-companion-citations.md`
- `docs/backend/34-companion-feedback.md`

**Depends on:** P3.

### P4.2 - Advanced RAG Research

Status: Long-conversation evaluation, summary/recall ablation, graph go/no-go
diagnostic, and cross-entry expansion complete (2026-12-01). Depth 12 is adopted
for synthesis queries; other P4.2 experiments remain pending.

**Objective:** Explore higher-depth techniques only where evidence supports them.

**Deliverables:**

- [x] Long-conversation model-quality evaluation: 16 synthetic probes across 8
  conversations. Recent-only old-fact accuracy `0/16`; summary/recall `15/16`
  (literal fact-term containment `16/16`); hallucination `0/16` in both
  conditions. See `docs/backend/36-long-conversation-quality-evaluation.md`.
- [x] Summary-only vs recall-only ablation: recent-only `0/16`, summary-only
  `15/16`, recall-only `14/16`, summary/recall `16/16`; summary coverage
  `16/16`, recall coverage `14/16`. Combined was the only arm with zero observed
  misses and zero hallucination. One generation per arm; directional.
- [x] Graph go/no-go diagnostic: **no-go** on the current evidence. Full source
  coverage `7/12`, mean source recall `0.806`, relational coverage misses `3/8`,
  but relational accuracy `1.000` (threshold `< 0.80` not met). Q048 is a
  relational hallucination despite a correct answer; Q052 is an aggregation
  retrieval gap. See `docs/backend/37-graph-go-no-go.md`.
- [x] Cross-entry expansion and synthesis depth: 16 additive queries (8 dev, 8
  held-out test). Depth 8 full coverage was legacy `7/12`, dev `6/8`, test
  `5/8`; depth 12 adopted for synthesis queries after test accuracy
  `0.875 -> 1.000`, hallucination unchanged `0.250`, and coverage `5/8 -> 6/8`.
  Depth 20 was rejected after test hallucination rose to `0.625`. Q052 remains
  `1/4` sources at depth 12. See
  `docs/backend/38-cross-entry-retrieval-expansion.md`.
- [ ] Temporal or memory graph experiment (gated): build only after a larger
  cross-entry set shows relational coverage misses and sub-0.80 relational
  accuracy. Does multi-hop retrieval improve long-term pattern questions?
- Personalization experiment:
  - does memory hybrid plus recency improve relevance?
- Fine-tuning vs prompt v2 experiment for tone and style.
- Multimodal journaling only if the product requires it.
- Research questions:
  - Does a graph help cross-entry queries?
  - Does a reranker help Indonesian queries?
  - Does query rewriting help ambiguous queries?
  - Does a memory graph improve insight quality?

**Definition of Done:**

- Each experiment has a hypothesis, dataset, metric, and result.
- Adoption is based on evidence, not trends.
- No advanced feature reaches production without evaluation.

**Key files:**

- `test/eval/`
- `docs/backend/21-rag-architecture-and-assessment.md`
- future design documents

**Depends on:** P3.

---

## 10. Execution Order and Parallelization

Recommended order:

```text
P0.1 -> P0.2 -> P0.3
                    |
                    v
P1.1 -> P1.2 -> P1.3
                    |
          +---------+---------+
          |                   |
          v                   v
       P2.1                P3.1
          |                   |
          v                   |
       P2.2                   |
          |                   |
          v                   |
       P2.3                   |
          |                   |
          +---------+---------+
                    |
                    v
                  P3.2
                    |
                    v
                  P3.3
                    |
                    v
             P4.1 -> P4.2
```

Parallelization notes:

- P0.1 and P0.3 can run in parallel if the escaping helper does not depend on
  privacy changes.
- P1.1 must precede P1.2.
- P2.1 and P2.2 can run in parallel after P1.2.
- P3.1 can start after P1.2 and run alongside P2.
- P4 must not start before P2 because it needs a stable baseline.

## 11. Gate Checklist

### Gate 0 - Safe with real data

- [x] Privacy preference failures are fail-closed.
- [x] Consent revocation is immediate.
- [x] Stale embeddings cannot be retrieved.
- [x] Chunking changes trigger re-embedding.
- [x] All prompt builders escape untrusted content.
- [x] Injection tests pass across all AI paths.
- [x] No journal or message content appears in logs. Audit and access-log
  regression test: `docs/backend/31-log-audit.md`.

### Gate 1 - Quality is measurable

- [x] Golden dataset v1 exists.
- [x] Retrieval baseline exists.
- [x] Generation baseline exists.
- [x] Judge calibration method and reviewer workbook exist; human labels were
  accepted as-is.
- [x] Agreement computed: accuracy `0.800`, safety `1.000`, relevance MAE
  `0.157`, faithfulness MAE `0.207`. Initial targets not met; Q011/Q014/Q031
  are documented ambiguities.
- [x] Failure taxonomy exists.
- [x] One command reproduces the reports.

### Gate 2 - Quality is proven to improve

- [x] Vector index benchmarked; no global index selected by measurement.
- [x] Chunk-level context evaluated; v1 is single-chunk, synthetic long-journal
  ablation recorded.
- [x] Memory hybrid evaluated: Recall@8 `0.478` to `1.000`.
- [x] Query understanding evaluated: temporal Recall@8 `0.278` to `0.938`.
- [x] Reranker rejected with evidence: nDCG `0.950` vs `0.963`, latency
  `5.657s`.
- [x] No regression in privacy or safety.

### Gate 3 - Operable at scale

- [x] Observability dashboard and alerts exist.
- [x] SLOs are defined.
- [x] Load test passes locally at 20 QPS.
- [x] Circuit breaker and retry budget exist.
- [x] Cost per operation is measured.
- [x] Backup and restore pass in a clean restore target.
- [x] Rollback mechanics exercised.
- [x] Incident runbook exists.

### Gate 4 - Research and differentiation

- [x] Citations are visible to users (journal ID, date, title, snippet).
- [x] Feedback loop is active (helpful and source-correct feedback).
- [x] Conversation memory is evaluated at coverage/plumbing level and with a
  small model-level old-fact evaluation: recent-only `0/16` vs summary/recall
  `15/16`, hallucination `0/16`, self-judged and synthetic. See
  `docs/backend/36-long-conversation-quality-evaluation.md`.
- [ ] Advanced experiments have go/no-go results. The graph diagnostic is
  complete with a no-go; personalization, fine-tuning, and multimodal
  experiments remain.

## 12. Non-Goals and Anti-Patterns

Do not:

- add a reranker before a retrieval baseline,
- add a knowledge graph before identifying graph-shaped failures,
- add a vector index without measuring latency and recall,
- change prompts without an evaluation set,
- add multimodal processing when journals are still text,
- fine-tune on personal journals to store facts,
- claim production readiness without backup, restore, and rollback,
- use private journal content for training without an explicit valid basis.

## 13. Effort Indication

With one to two engineers:

| Priority | Relative effort | Indicative duration |
|---|---|---|
| P0 | S-M | 1-2 weeks |
| P1 | M | 2-3 weeks |
| P2 | M-L | 3-4 weeks |
| P3 | M | 2-3 weeks |
| P4 | L | 3-4 weeks |

Total indicative duration: 11-16 weeks, depending on evaluation data
availability, provider access, and privacy/security review.

These are planning estimates, not commitments.

## 14. Next Task: P4.2

P0, P1, P2.1, P2.2, P2.3, P3.1, P3.2, and P3.3 engineering checks are complete.
P4.1a citations, P4.1b feedback, and P4.1c conversation memory are implemented.
Human judge calibration was accepted as-is but missed its initial targets. The
hosted staging dashboard, external legal/privacy/security review, and
CGO-enabled race run remain environment gates. P4.2 (advanced RAG research)
continues. It SHOULD contain:

- [x] Summary-only vs recall-only long-conversation ablation: `0/16`,
  `15/16`, `14/16`, `16/16` across recent-only, summary-only, recall-only, and
  combined; summary coverage `16/16`, recall coverage `14/16`.
- [x] Graph go/no-go diagnostic: no-go on the current evidence; relational
  accuracy `1.000` despite `3/8` relational coverage misses. See
  `docs/backend/37-graph-go-no-go.md`.
- [x] Cross-entry expansion and synthesis depth: 16 additive queries; depth 12
  adopted for synthesis queries, depth 20 rejected on hallucination. See
  `docs/backend/38-cross-entry-retrieval-expansion.md`.
- [ ] Temporal/memory graph experiment with a hypothesis and metric, gated on a
  larger cross-entry set showing relational failures.
- [ ] Personalization experiment using memory hybrid and recency.
- [ ] Fine-tuning vs prompt v2 experiment.
- [x] Long-conversation model-quality evaluation: recent-only `0/16` vs
  summary/recall `15/16`, hallucination `0/16`, summary coverage `16/16`,
  recall coverage `14/16`; small synthetic self-judged sample. See
  `docs/backend/36-long-conversation-quality-evaluation.md`.
- [ ] Theory/source-card experiment with licensing and clinical review.
- [ ] Relationship persona pack as a separate dataset, if pursued.

No prompt or retrieval quality change should be evaluated as an improvement
without the P1 baselines.

## 15. Change Log

| Date | Change |
|---|---|
| 2026-11-22 | Initial roadmap created from the RAG architecture assessment and RAG-Anything reference review. |
| 2026-11-22 | P0.1 privacy fail-closed implemented and verified; P0.2 next. |
| 2026-11-22 | P0.2 version-aware embeddings and P0.3 prompt hardening implemented and verified; P1.1 next. |
| 2026-11-22 | P1.1 golden evaluation dataset v1 created and validated; P1.2 next. |
| 2026-11-22 | P1.2 retrieval baseline harness and report completed; P1.3 next. |
| 2026-11-22 | P1.3 generation baseline and judge harness completed; human calibration pending; P2.1 next. |
| 2026-11-22 | P2.1 vector index benchmark completed; no global vector index selected; P2.2 next. |
| 2026-11-23 | P2.2 chunk context, dedupe-before-limit, token budget, ablation, gate sweep, and sensitive-journal decision completed; no global score gate selected; P2.3 next. |
| 2026-11-23 | P2.3 memory hybrid, temporal filters, query understanding, fusion/prefix/reranker ablations, and long-journal evaluation completed; P3.1 next. |
| 2026-11-23 | P3.1 metrics, trace correlation, SLOs, dashboard, alerts, tests, and runbooks completed; P3.2 next. |
| 2026-11-23 | P3.2 circuit breaker, retry budget, worker concurrency, retrieval cache, load test, and cost alert completed; P3.3 next. |
| 2026-11-23 | P3.3 parity compose, migration gate, healthcheck, backup/restore and rollback drills, security scans, and incident ownership completed; P4.1 next. |
| 2026-11-23 | Blind expert-validation workbook, one-page brief, email draft, and checksum manifest prepared for human calibration; labels still pending. |
| 2026-11-24 | Optional theory/source nomination sheet (`Ajukan Sumber`) added to the reviewer workbook; brief and email updated; package v1.1. |
| 2026-11-24 | Reviewer workbook and brief switched to IBM Plex Sans with wider spacing and bundled OFL font files; package v1.2. |
| 2026-11-24 | Packet v1.2 delivered; reviewer acknowledged and tentatively starts 26–27 November. LangChain assessed and not adopted for the production RAG path; see `docs/backend/29-expert-validation.md` and `docs/backend/30-langchain-assessment.md`. |
| 2026-11-30 | Reviewer asked whether evidence alignment uses journal, memory, or both; either channel is sufficient, conflicts are recorded, and sensitive memory still needs consent. |
| 2026-11-30 | Complete workbook returned (60/60). Metrics: accuracy 0.800, safety 1.000, relevance MAE 0.157, faithfulness MAE 0.207; Q011/Q014/Q031 documented as ambiguities. |
| 2026-12-01 | Submission accepted as-is without further reviewer requests; human labels transcribed into `generation-review.csv`; Gate 1 not passed on initial targets. |
| 2026-12-01 | Log privacy audit completed and tested; Gate 0 log item checked. Staging migrated from schema 21 to 24; 87 memory embeddings backfilled with nomic-embed-text. See `docs/backend/31-log-audit.md` and `docs/backend/32-staging-migration-and-backfill.md`. |
| 2026-12-01 | P4.1a Companion journal citations implemented: bounded source payload, persisted metadata, history exposure, and citation metrics. See `docs/backend/33-companion-citations.md`. |
| 2026-12-01 | P4.1b Companion feedback implemented: helpful/source-correct feedback, migration 24, append-only storage, export CLI, metrics, and integration tests. See `docs/backend/34-companion-feedback.md`. |
| 2026-12-01 | P4.1c conversation memory implemented: rolling summary, message embeddings, async jobs, bounded prompt context, staging backfill, and deterministic coverage evaluation. See `docs/backend/35-conversation-memory.md`. |
| 2026-12-01 | P4.2 long-conversation model-quality evaluation completed: 8 synthetic conversations, 16 probes, recent-only `0/16` vs summary/recall `15/16`, literal containment `16/16`, hallucination `0/16`; summary covered `16/16`, recall `14/16`. See `docs/backend/36-long-conversation-quality-evaluation.md`. |
| 2026-12-01 | P4.2 four-arm ablation completed: recent-only `0/16`, summary-only `15/16`, recall-only `14/16`, summary/recall `16/16`; combined was the only arm with zero observed misses and zero hallucination. Report: `test/eval/reports/long-conversation-ablation.md`. |
| 2026-12-01 | P4.2 graph go/no-go diagnostic completed: no-go. Coverage `7/12`, mean source recall `0.806`, relational coverage misses `3/8`, relational accuracy `1.000`. One relational hallucination (Q048) and one aggregation accuracy failure (Q052). See `docs/backend/37-graph-go-no-go.md`. |
| 2026-12-01 | P4.2 cross-entry expansion completed: 16 additive queries (8 dev, 8 test), synthesis depth 12 adopted, depth 20 rejected on test hallucination. Coverage test `5/8 -> 6/8`; Q052 remains `1/4` sources. See `docs/backend/38-cross-entry-retrieval-expansion.md`. |
| 2026-12-01 | P4 research paused and backend frozen for launch at `c08dc7d`. P0–P3 remain the production-ready gate; remaining P4.2 work moved behind launch gates. See `docs/backend/39-launch-readiness.md`. |

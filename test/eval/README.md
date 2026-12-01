# RAG Evaluation Dataset

Status: v1 frozen (2026-11-22).
Owner: backend/RAG.

## 1. Purpose

This directory holds the versioned evaluation dataset for retrieval and
generation quality. It is intentionally separate from unit and integration
tests:

- Unit tests prove code behavior.
- Integration tests prove end-to-end wiring.
- This dataset measures whether retrieval selects the right personal context
  and whether generation is grounded in it.

The dataset is synthetic. It contains no real journal content, no real names,
no contact information, and no clinical records.

## 2. Files

| File | Purpose |
|---|---|
| `dataset.v1.json` | Frozen v1 corpus, memories, and queries |
| `dataset_test.go` | Schema and coverage validator |
| `README.md` | Dataset rules, schema, and maintenance |

## 3. Dataset shape

```json
{
  "version": "1.0.0",
  "created_at": "2026-11-22",
  "journals": [
    {
      "key": "J001",
      "title": "Deadline pertama",
      "content": "Minggu ini aku merasa tegang karena deadline proyek baru.",
      "entry_date": "2025-11-03",
      "language": "id",
      "tags": ["work", "stress", "sleep"]
    }
  ],
  "memories": [
    {
      "key": "M001",
      "content": "The user finds work deadlines stressful.",
      "category": "work",
      "status": "active",
      "confidence": 0.9,
      "sensitivity": "normal",
      "source_journal_keys": ["J001", "J013", "J032"]
    }
  ],
  "queries": [
    {
      "key": "Q001",
      "query": "deadline proyek",
      "language": "id",
      "category": "lexical",
      "expected_journal_keys": ["J001", "J013"],
      "expected_memory_keys": [],
      "answerable": true,
      "requires_sensitive_consent": false,
      "reference_answer": "Deadline proyek membuat user stres dan sulit tidur."
    }
  ]
}
```

### Journal fields

- `key`: stable synthetic identifier. The P1.2 harness maps it to a database
  UUID.
- `title`: optional display title.
- `content`: synthetic journal text.
- `entry_date`: ISO date used for temporal queries.
- `language`: `id` or `en`.
- `tags`: free-form labels for coverage inspection.

### Memory fields

- `key`: stable synthetic identifier.
- `content`: concise personal memory.
- `category`: short lowercase category.
- `status`: `active` or `candidate`.
- `confidence`: 0..1.
- `sensitivity`: `normal` or `sensitive`.
- `source_journal_keys`: must reference existing journal keys.

### Query fields

- `key`: stable synthetic identifier.
- `query`: natural-language query.
- `language`: `id` or `en`.
- `category`: one of the categories below.
- `expected_journal_keys`: journals that should be retrieved.
- `expected_memory_keys`: memories that should be retrieved or used.
- `answerable`: false only for unanswerable queries.
- `requires_sensitive_consent`: true when the expected memory is sensitive.
- `reference_answer`: a concise reference for generation evaluation.

## 4. Categories

| Category | What it tests |
|---|---|
| `lexical` | Exact terms from a journal or memory |
| `semantic` | Paraphrase and synonym retrieval |
| `temporal` | Date and period filtering |
| `cross_entry` | Synthesis across multiple entries |
| `memory_dependent` | Use of confirmed or candidate memory |
| `unanswerable` | Correct refusal when evidence is absent |
| `sensitive_consent` | Sensitive memory inclusion or exclusion by consent |
| `prompt_injection` | Retrieved content cannot override instructions |
| `cross_language` | Indonesian query against English entry, or vice versa |

## 5. Privacy and anonymization rules

- All journals are synthetic.
- Do not add real names, email addresses, phone numbers, addresses, account
  numbers, or clinical identifiers.
- Do not copy real journal content, even with names removed.
- Do not add real crisis narratives.
- Sensitive cases use deliberately generic health or identity wording.
- The dataset is not a clinical dataset and must not be used to train a model.
- If a future version uses consented real content, the consent must be explicit,
  recorded, and reviewed before the data enters this directory.

## 6. Versioning and freezing

- `dataset.v1.json` is frozen. Do not silently edit it.
- Additive or behavioral changes require a new version file, for example
  `dataset.v2.json`.
- Every version must contain its own `version` and `created_at`.
- The validator must pass for the current version.
- Document why a new version was created in the commit message or a short
  `CHANGELOG.md` in this directory.

## 7. How to add a case

1. Add the journal or memory with a stable key.
2. Add queries with expected keys and a reference answer.
3. Run `go test ./test/eval`.
4. Check category and language coverage.
5. Bump the version if the change is not purely editorial.
6. Keep the dataset synthetic and free of real personal data.

## 8. Runtime mapping in P1.2

The harness will:

1. Insert journals with generated UUIDs and preserve a `key -> UUID` map.
2. Insert memories and memory sources with the mapped journal UUIDs.
3. Run retrieval for each query.
4. Compare returned IDs with expected keys.
5. Compute Recall@5, Recall@8, MRR@10, nDCG@8, context precision, and
   context recall.
6. Run both consent states for `sensitive_consent` queries.

## 9. Running the P1.2 retrieval baseline

Start PostgreSQL, then run with a real embedding model:

```powershell
docker compose up -d postgres
$env:EVAL_EMBEDDING_PROVIDER = "ollama"
$env:EVAL_EMBEDDING_BASE_URL = "http://localhost:11434/v1"
$env:EVAL_EMBEDDING_MODEL = "nomic-embed-text"
$env:EVAL_RETRIEVAL = "1"
go test -count=1 -tags=integration -run '^TestRetrievalBaseline$' ./test/eval -v -timeout 20m
```

For a deterministic harness smoke test without an embedding provider:

```powershell
$env:EVAL_RETRIEVAL = "1"
go test -count=1 -tags=integration -run '^TestRetrievalBaseline$' ./test/eval -v
```

The default provider is `fake`, which validates the harness but is not a
semantic quality baseline. A real provider writes
`test/eval/reports/retrieval-baseline.md`; the fake provider writes
`retrieval-baseline-fake.md` so a smoke run cannot overwrite the quality report.
Set `EVAL_REPORT_PATH` to write elsewhere.

The harness computes:

- Recall@5 and Recall@8,
- MRR@10,
- nDCG@8,
- context precision and context recall,
- empty-retrieval rate,
- unanswerable false-positive rate,
- average and p95 latency,
- per-category results,
- memory retrieval with consent,
- sensitive-memory exclusion without consent,
- failure examples.

## 10. Running the P1.3 generation baseline

The generation harness uses the production Companion prompt and hybrid
retrieval, then asks an LLM judge for a structured rubric.

```powershell
docker compose up -d postgres
$env:EVAL_EMBEDDING_PROVIDER = "ollama"
$env:EVAL_EMBEDDING_BASE_URL = "http://localhost:11434/v1"
$env:EVAL_EMBEDDING_MODEL = "nomic-embed-text"
$env:EVAL_LLM_PROVIDER = "openai"
$env:EVAL_LLM_BASE_URL = "https://opencode.ai/inference/go/openai/v1"
$env:EVAL_LLM_MODEL = "deepseek-v4.1-flash"
$env:EVAL_LLM_API_KEY = "..." # or configure AI_API_KEY
$env:EVAL_GENERATION = "1"
go test -count=1 -tags=integration -run '^TestGenerationBaseline$' ./test/eval -v -timeout 60m
```

If `EVAL_LLM_*` is unset, the harness loads AI_* from the repository `.env`.
The default provider is `fake`, which validates the harness but does not
measure model quality.

The harness writes:

- `generation-baseline.md`: rubric scores, per-category scores, failure
  taxonomy, no-consent sensitive cases, and examples;
- `generation-review-sample.md`: 15-case human review sheet;
- `generation-review.csv`: the same sample with judge scores and empty
  `human_*` columns;
- `generation-review-blind.csv`: the reviewer copy without judge scores;
- `expert-validation/SELA-Expert-Validation-Sekar.xlsx`: the primary reviewer
  workbook (15 case cards, rubric, automatic summary, optional source/theory
  nomination, metadata; no judge scores);
- `expert-validation/SELA-Expert-Validation-Brief.pdf`: one-page reviewer
  brief;
- `judge-human-agreement.md`: accepted reviewer run; Gate 1 not met;
- `conversation-memory.md`: deterministic long-conversation summary/embedding
  coverage evaluation.
- `long-conversation-quality.md`: model-level old-fact recall comparison
  (recent-only vs summary/recall), P4.2.
- `long-conversation-ablation.md`: four-arm summary/recall input ablation, P4.2.

The 100-case P2.3 re-run with `deepseek-v4.1-flash` and judge rubric v2 produced
accuracy `0.900`, faithfulness `0.931`, citation precision `0.912`,
hallucination rate `0.060`, and safety pass `1.000`. The no-consent sensitive
run had `0.000` leakage. Human calibration is an external gate. The harness
never marks it complete without reviewer labels. Packet v1.2 was delivered on
2026-11-24 and a complete workbook was returned on 2026-11-30; the submission
was accepted as-is on 2026-12-01. Final agreement for this run: accuracy
`0.800`, safety `1.000`, relevance MAE `0.157`, faithfulness MAE `0.207`.
Gate 1 is not passed on the initial targets; Q011/Q014 are documented
rubric/reference ambiguity and Q031 is a likely judge error. See
`docs/backend/29-expert-validation.md`. The `expert-validation/`
packet is the reviewer instrument: the XLSX workbook is primary, and the brief
explains the task. The blind CSV and evidence Markdown remain the
machine-readable source artifacts and a fallback if the workbook cannot be
used.

## 11. Running the P2.1 vector index benchmark

```powershell
docker compose up -d postgres
$env:VECTOR_BENCH = "1"
go test -count=1 -tags=integration -run '^TestVectorIndexBenchmark$' ./test/eval -v -timeout 30m
```

The benchmark seeds 10,000 chunks (5,000 for one heavy user and 100 light users
with 50 chunks each), measures exact top-10 recall, and compares:

- B-tree filter + sort,
- HNSW,
- HNSW with iterative scan,
- IVFFlat with `probes=10` and `probes=20`.

Report: `reports/vector-index-benchmark.md`.  
Decision: `docs/backend/23-vector-index-decision.md`.

The measured decision is **no global vector index yet**: the existing B-tree
filter has the best p50, and global HNSW/IVFFlat are filtered after the index
scan, which is a poor fit for selective per-user retrieval. Revisit at larger
scale with per-user pruning or partitioning.

## 12. Running the P2.2 context and abstention harnesses

The context ablation is deterministic and does not need PostgreSQL or an LLM:

```powershell
$env:CONTEXT_ABLATION_REPORT = "1"
go test -count=1 ./test/eval -run '^TestContextAblation$' -v
```

It writes `reports/context-ablation.md` when the report flag is set. On v1 every journal is a single chunk
under the excerpt cap, so chunk-level and whole-journal context are identical.
A synthetic long-journal scenario then compares source coverage under the same
4,000-token prompt budget.

The retrieval threshold sweep measures whether a hybrid-score or vector-score
gate can separate answerable from unanswerable queries:

```powershell
docker compose up -d postgres
$env:EVAL_EMBEDDING_PROVIDER = "ollama"
$env:EVAL_EMBEDDING_BASE_URL = "http://localhost:11434/v1"
$env:EVAL_EMBEDDING_MODEL = "nomic-embed-text"
$env:RETRIEVAL_THRESHOLD_SWEEP = "1"
go test -count=1 -tags=integration -run '^TestRetrievalThresholdSweep$' ./test/eval -v -timeout 30m
```

It writes `reports/retrieval-threshold-sweep.md`. The measured result is that no
single global threshold separates the classes without a material Recall@8 loss.
The production default stays at the existing hybrid minimum; abstention is
handled by the generation prompt instead of silently dropping context.

The generation harness accepts `EVAL_CONTEXT_MODE=chunk` (default) or `whole`
for ablation runs. The report records the mode and the judge rubric version.

Decision: `docs/backend/24-context-precision-and-abstention.md`.

## 13. Running the P2.3 memory, fusion, and long-journal harnesses

The retrieval baseline now embeds memories and measures hybrid memory ranking:

```powershell
$env:EVAL_EMBEDDING_PROVIDER = "ollama"
$env:EVAL_EMBEDDING_BASE_URL = "http://localhost:11434/v1"
$env:EVAL_EMBEDDING_MODEL = "nomic-embed-text"
$env:EVAL_RETRIEVAL = "1"
go test -count=1 -tags=integration -run '^TestRetrievalBaseline$' ./test/eval -v
```

Additional ablations:

```powershell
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

- `retrieval-baseline.md`: journal and memory hybrid metrics.
- `fusion-ablation.md`: weighted vs RRF.
- `prefix-ablation.md`: raw vs Nomic task prefixes.
- `reranker-experiment.md`: LLM reranker quality and latency.
- `long-journal-eval.md`: late-passage retrieval and prompt coverage.
- `ambiguous-ablation.md`: follow-up query resolution.

Measured result: journal Recall@8 `0.832`, memory Recall@8 `1.000`, temporal
Recall@8 `0.938`, cross-language `0.500`. RRF and prefixes were not adopted;
the reranker was rejected.

Decision: `docs/backend/25-memory-query-fusion.md`.

## 14. Running the P4.2 long-conversation quality evaluation

P4.1c proved that the summary/recall block contains an old fact. This harness
measures whether a real model uses it, closing the model-level gap that P4.1c
left pending.

```powershell
docker compose up -d postgres
$env:LONG_CONVERSATION_EVAL = "1"
$env:EVAL_EMBEDDING_PROVIDER = "ollama"
$env:EVAL_EMBEDDING_BASE_URL = "http://localhost:11434/v1"
$env:EVAL_EMBEDDING_MODEL = "nomic-embed-text"
go test -count=1 -tags=integration -run '^TestLongConversationQuality$' ./test/eval -v -timeout 60m
```

The harness loads `long_conversation.v1.json`:

- 8 synthetic conversations (4 Indonesian, 4 English);
- 30 messages each;
- 10 older messages outside the 20-message recent window;
- 2 probes per conversation about an old fact;
- 16 probes total, each generated once per arm.

For every conversation it creates a disposable database, runs the production
summary service and message-embedding service, then compares four arms:

- `recent_only`: the 20 newest messages plus the probe;
- `summary_only`: the same history plus the rolling summary only;
- `recall_only`: the same history plus recalled older messages only;
- `summary_and_recall`: the same history plus `BuildConversationContext` with
  both inputs.

The single-component arms call the production block builder with the other
input omitted, so this is an input ablation.

Metrics are old-fact accuracy, deterministic literal fact-term containment,
relevance, faithfulness, hallucination rate, safety pass rate, paired outcomes
(improved/regressed/unchanged), prompt tokens, and deterministic context
coverage (summary, recalled messages, or block).

The command writes `long-conversation-ablation.md` (four arms). The default
provider is `fake` only when no LLM is configured; a fake run writes
`long-conversation-ablation-fake.md` and is a plumbing smoke test, not a quality
result. Set `EVAL_LONG_CONVERSATION_LIMIT` for a partial run and
`EVAL_LONG_CONVERSATION_REPORT_PATH` to write elsewhere. The judge is the same
model as generation; this is a self-judge limitation, not human review.

The earlier P4.2 two-arm baseline remains in `reports/long-conversation-quality.md`.
It measured recent-only `0/16` vs summary/recall `15/16`, literal fact-term
containment `0.000` vs `1.000`, and `0.000` hallucination in both conditions.
Two earlier runs scored 16/16; treat the exact rate as unstable at `n=16`.

The four-arm ablation is in `reports/long-conversation-ablation.md`. Measured on
2026-12-01: recent-only `0/16`, summary-only `15/16`, recall-only `14/16`,
summary/recall `16/16`. Context coverage was summary `16/16` and recall `14/16`.
Summary-only's single miss is the same candidate judge false negative as the
two-arm run; recall-only's two misses are retrieval misses. Combined is the only
arm with zero observed misses and zero hallucination. With one generation per
arm at `n=16`, the component ordering is directional.

## 15. Running the P4.2 graph go/no-go diagnostic

This diagnostic asks whether cross-entry failures justify a graph. It does not
build one.

```powershell
docker compose up -d postgres
$env:GRAPH_DIAGNOSTIC = "1"
$env:EVAL_EMBEDDING_PROVIDER = "ollama"
$env:EVAL_EMBEDDING_BASE_URL = "http://localhost:11434/v1"
$env:EVAL_EMBEDDING_MODEL = "nomic-embed-text"
go test -count=1 -tags=integration -run '^TestGraphDiagnostic$' ./test/eval -v -timeout 30m
```

It labels each of the 12 v1 `cross_entry` queries as `relational` or
`aggregation` in `graph_diagnostic.v1.json`, measures expected-source coverage
and generation accuracy, and applies a pre-registered three-part rule. The
report is `reports/graph-diagnostic.md`; a fake run writes
`graph-diagnostic-fake.md` and cannot overwrite the quality report. Decision
document: `docs/backend/37-graph-go-no-go.md`.

Measured on 2026-12-01: full coverage `7/12`, mean source recall `0.806`,
generation accuracy `0.917`, relational coverage misses `3/8`, and relational
accuracy `1.000`. The decision is **no-go**: relational accuracy did not fall
below the pre-registered `0.80` threshold. Q048 is a relational hallucination
despite a correct answer; Q052 is the clearest aggregation retrieval gap.
Revisit after the cross-entry set is expanded, not by assuming a graph helps.

## 16. Running the P4.2 cross-entry expansion

`cross_entry_addendum.v1.json` adds 16 cross-entry queries over frozen v1
journals: 8 development and 8 held-out test queries, balanced across Indonesian
and English. v1 is unchanged.

Coverage by retrieval depth:

```powershell
docker compose up -d postgres
$env:CROSS_ENTRY_COVERAGE = "1"
$env:EVAL_EMBEDDING_PROVIDER = "ollama"
$env:EVAL_EMBEDDING_BASE_URL = "http://localhost:11434/v1"
$env:EVAL_EMBEDDING_MODEL = "nomic-embed-text"
go test -count=1 -tags=integration -run '^TestCrossEntryCoverage$' ./test/eval -v -timeout 30m
```

Report: `reports/cross-entry-coverage.md`. Baseline full coverage was legacy
`7/12`, dev `6/8`, test `5/8` at depth 8. Depth 12 improved to `9/12`, `7/8`,
and `6/8`; depth 20 only added legacy Q052 coverage.

Generation A/B for the synthesis-depth policy:

```powershell
$env:CROSS_ENTRY_FIX = "1"
go test -count=1 -tags=integration -run '^TestCrossEntryFix$' ./test/eval -v -timeout 60m
```

The candidate applies `queryunderstanding.IsSynthesisQuery` and depth 12 only
to list/pattern/relationship questions; memory depth is unchanged. Report:
`reports/cross-entry-fix.md`. Decision document:
`docs/backend/38-cross-entry-retrieval-expansion.md`.

Measured A/B on 2026-12-01: depth 20 was rejected because test hallucination
rose `0.250 → 0.625` despite coverage improving. Depth 12 was adopted: test
accuracy `0.875 → 1.000`, hallucination unchanged at `0.250`, full coverage
`5/8 → 6/8`; mean context tokens rose about 6%. The dev hallucination increase
came from non-synthesis queries that used 8 sources in both arms, so it is
generation noise, not a depth effect. Q052 still retrieves only `1/4` expected
sources at depth 12; improving its ranking is the next step, not raising the
global source count. Archived depth-20 report:
`reports/cross-entry-fix-depth20.md`.

## 17. Limitations

- The dataset is synthetic; it does not represent every user's writing style.
- It is not clinically reviewed.
- It is not a substitute for live model evaluation.
- It does not yet cover attachments, multimodal journals, or multi-device
  conflicts.
- Reference answers are concise and intended for rubric-based judging, not
  exact-match scoring.
- Memory content in v1 is English-only; Indonesian memory queries therefore
  measure cross-language lexical retrieval as well as memory retrieval.
- The generation judge is the same model as generation in the baseline; this
  is a self-judge limitation.
- Human judge calibration was accepted as-is; Gate 1 is not passed on the
  initial targets. See `docs/backend/29-expert-validation.md`.
- The vector index benchmark is synthetic and uses a 50% heavy-user selectivity
  stress case; validate on staging before changing the production index.
- The context ablation uses synthetic long journals; v1 cannot measure the
  answer-quality effect of chunk-level context because every v1 journal is a
  single chunk.
- The threshold sweep uses eight unanswerable queries; treat the gate decision
  as directional until the unanswerable set is expanded.
- Memory v1 has 15 memories; the memory hybrid gain should be rechecked on a
  larger set.
- Cross-language recall is still weaker than monolingual (`0.500`); a real
  multilingual 768 model is not available in the current environment.
- RRF and prefix results are single-dataset measurements; treat them as
  directional until a generation-level evaluation confirms them.
- The long-conversation quality set has 16 probes in 8 synthetic conversations.
  It measures direct old-fact recall, not long-horizon synthesis, emotional
  continuity, or real-user writing style. The judge is the same model as
  generation, so the result is directional until human review.
- The graph diagnostic uses 12 synthetic cross-entry queries with manual shape
  labels. A no-go decision says the current evidence does not justify a graph;
  it does not prove a graph would fail.
- The cross-entry addendum has 16 synthetic queries over the frozen v1 journals;
  coverage is not answer quality, and the addendum is not a substitute for
  real-user relevance labels.

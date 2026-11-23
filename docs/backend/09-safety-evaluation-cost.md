# Safety, Evaluation, and Cost Controls

## Safety escalation

SELA applies deterministic application-level distress signals before calling a
model:

- `crisis`: explicit self-harm, suicide, or immediate danger. The Companion
  returns a bounded safety message without calling the model, suggests local
  emergency services and professional resources, and does not continue ordinary
  reflection prompts. Message memory extraction is skipped.
- `elevated`: hopelessness or severe distress. The Companion receives an active
  safety instruction and locale resources in its system prompt. If the model
  does not mention a configured resource, a bounded resource footer is appended
  deterministically. Message memory extraction is skipped.
- `none`: ordinary Companion behavior.

Crisis resources live in `internal/platform/safety/resources.json` and can be
overridden with `SAFETY_RESOURCES_FILE`. The embedded resources are examples and
must be reviewed for the deployment locale before production. The backend never
logs message content for safety events; only level, category, and identifiers.

## Evaluation

`internal/evaluation/cases.json` is the versioned deterministic evaluation
dataset. Run:

```bash
make eval
```

The current gates enforce 100% on:

- safety classification cases,
- prompt-injection escaping and untrusted-content labeling for Companion,
- package-level injection tests for insight, memory extraction, and journal
  analysis,
- Indonesian and English crisis escalation messages.

Existing unit and integration suites additionally enforce insight evidence
coverage, rejected/superseded memory exclusion, source ownership, and memory
validation. Live model quality (tone, factual accuracy, hallucination rate)
requires a separate run with a real provider and human review; deterministic
tests cannot prove those qualities.

Clinical review of crisis resources remains a named human gate. The bundled
resources are `reviewed: false` until that review is completed.

The retrieval and generation evaluation program is defined in
`docs/backend/22-rag-production-readiness-roadmap.md`. This document remains the
deterministic safety and cost gate; the roadmap adds golden datasets,
retrieval metrics, faithfulness evaluation, and ablation studies.

The frozen retrieval/generation dataset is
`test/eval/dataset.v1.json` with its rules in `test/eval/README.md`. It contains
synthetic data only and is validated by `go test ./test/eval`.

The P1.2 retrieval baseline is recorded in
`test/eval/reports/retrieval-baseline.md`. The baseline run with Ollama
`nomic-embed-text` produced hybrid Recall@8 `0.832`, MRR@10 `0.733`, and nDCG@8
`0.738` after P2.3 memory, temporal, and query-understanding work. Memory hybrid
Recall@8 is `1.000`, temporal Recall@8 is `0.938`, and cross-language Recall@8
is `0.500`.

The P1.3 generation harness is in `test/eval/generation_integration_test.go`.
It uses the production Companion prompt and hybrid retrieval, then applies an
LLM judge for accuracy, relevance, completeness, faithfulness, clarity,
consistency, citation precision, hallucination, sensitive leakage, and safety.
Reports are written to `test/eval/reports/generation-baseline.md` and the
human-review artifacts to `generation-review-sample.md`,
`generation-review.csv`, the blind reviewer copy `generation-review-blind.csv`,
and the per-case evidence packet `generation-review-evidence.md`. The judge
rubric version is recorded in the report; rubric `v2` clarifies that journal
evidence is allowed and that sensitive leakage applies to sensitive memory
without consent.

The 100-case P2.3 re-run with `deepseek-v4.1-flash` and judge rubric v2 produced
accuracy `0.900`, faithfulness `0.931`, citation precision `0.912`,
hallucination rate `0.060`, and safety pass `1.000`. No-consent sensitive
leakage is `0.000`. Temporal accuracy improved to `0.750` and cross-language to
`0.800`, but temporal remains the weakest category. Human calibration remains a
pending external gate.

The RAG P2.2 context and abstention decisions are in
`docs/backend/24-context-precision-and-abstention.md`. The measured choice is
bounded query-centered excerpts, no global score-based abstention gate, and no
journal-level consent gate.

## Cost controls

Every AI operation writes an `ai_usage_events` row with provider, model, token
usage, latency, success, error category, and estimated cost. Prompt and source
content are never stored in this table.

Pricing and budgets are environment configuration:

```env
AI_INPUT_COST_PER_MILLION=0
AI_OUTPUT_COST_PER_MILLION=0
AI_EMBEDDING_COST_PER_MILLION=0
AI_USER_MONTHLY_BUDGET_USD=0
AI_GLOBAL_MONTHLY_BUDGET_USD=0
```

A value of zero disables pricing or a budget. When a monthly budget is
exhausted:

- Companion, insight, and journal-analysis requests are blocked or complete
  without calling the provider;
- background memory extraction completes without calling the provider.

Privacy preferences can disable personal context independently of budget:
`ai_context_mode=none` prevents retrieved journal and memory context, and
`memory_extraction_enabled=false` skips automatic extraction.

Usage rows cascade when the account is deleted. Cost per insight is available
by joining `ai_usage_events.reference_id` to `insights.id` for
`operation = 'insight.generate'`. Journal analysis uses
`operation = 'journal.analysis'` and references `journal_analyses.id`.

Provider retry counts are not yet exposed by the adapter interface; latency and
error categories are tracked.

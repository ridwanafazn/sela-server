# SELA AI System Design

Version: 1.5

> Scope note (2026-11-21, updated 2026-12-02): scheduled weekly/monthly insights
> are MVP. Per-entry journal analysis is post-MVP; its backend and mobile
> controls are implemented, with device validation pending. Users can control AI
> personal-context categories and automatic memory extraction. Sensitive memory
> requires explicit consent. See `10-product-vision-decisions.md`.

## 1. Purpose

This document defines how SELA uses AI to support journaling, personal reflection, memory, and insight generation.

The AI system must prioritize:

- Personal relevance.
- Context accuracy.
- Evidence traceability.
- User privacy.
- Uncertainty awareness.
- Consistent behavior.
- Provider independence.

## 2. AI Capabilities

Initial capabilities:

1. Companion responses.
2. Contextual journal understanding.
3. Structured memory extraction.
4. Hybrid retrieval.
5. On-demand insight generation.
6. Scheduled insight generation (MVP; user opt-in).
7. Conversation summarization where useful.
8. Per-entry journal analysis (post-MVP; backend implemented).

## 3. Architecture

```text
User Request
    |
    v
Request Validation
    |
    v
User Authorization
    |
    v
Context Planning
    |
    +---- Profile and Preferences
    |
    +---- Recent Conversation
    |
    +---- Relevant Journals
    |
    +---- Relevant Memories
    |
    v
Context Filtering and Ranking
    |
    v
Prompt Construction
    |
    v
LLM Provider Adapter
    |
    v
Output Validation
    |
    v
Persistence
    |
    v
Response
```

## 4. Provider Abstraction

The application must not depend directly on one LLM provider.

Define an internal interface for text generation.

Conceptual example:

```go
type GenerateRequest struct {
    Model       string
    System      string
    Messages    []Message
    Temperature float64
    MaxTokens   int
}

type GenerateResponse struct {
    Content      string
    Model        string
    InputTokens  int
    OutputTokens int
    FinishReason string
}

type LLMProvider interface {
    Generate(
        ctx context.Context,
        request GenerateRequest,
    ) (*GenerateResponse, error)
}
```

Embedding generation should use a separate interface.

Provider adapters should handle:

- API authentication.
- Request formatting.
- Response parsing.
- Timeout.
- Retry.
- Provider error mapping.
- Usage metadata.

## 5. Companion Pipeline

The Companion pipeline should:

1. Validate the user request.
2. Load the conversation.
3. Verify conversation ownership.
4. Load relevant recent messages.
5. Load user preferences.
6. Retrieve relevant personal context.
7. Apply privacy and relevance filtering.
8. Construct the prompt.
9. Call the selected provider.
10. Validate the response.
11. Persist the assistant message.
12. Return the response.

## 6. Context Hierarchy

Recommended context priority:

1. Current user message.
2. Recent conversation messages.
3. Relevant explicit user preferences.
4. Relevant confirmed memories.
5. Relevant journal evidence.
6. Relevant unconfirmed memory hypotheses.
7. General framework knowledge.

A lower-priority source must not override a more direct and recent user statement without a clear reason.

Sensitive memories are excluded from the context hierarchy unless active,
recorded consent covers the current operation.

Personal-context categories are gated by `privacy_preferences`:

- `none` excludes retrieved journal evidence and memories from Companion and
  insight generation. Companion still uses the active conversation.
- `journals` allows journal and conversation context but excludes memories.
- `journals_and_memories` matches the full hierarchy above.
- `memory_extraction_enabled=false` prevents automatic extraction of new
  memories.
- Per-entry analysis remains an explicit request for one entry.
- Theme extraction is off until `theme_extraction_enabled` is true, and `none`
  keeps it off. It reads one published journal at a time with the
  `theme_extraction` prompt, suggests at most three short subjects, and never
  overrides a theme the user added, removed, renamed, merged, or deleted.
- Changing a preference does not delete existing data.

## 7. Memory Model

SELA uses hybrid memory.

### Original records

Original journals and messages are retained as primary evidence.

### Structured memories

Structured memories provide compact, searchable personal context.

Examples:

- Stable preferences.
- Long-term goals.
- Recurring concerns.
- Important life events.
- Repeated behavior patterns.
- User-confirmed facts.

### Memory metadata

Each memory should include:

- Category.
- Content.
- Confidence.
- Status.
- Source references.
- Created date.
- Last confirmation date.
- Validity information where applicable.

### Memory rules

- Extraction may be automatic.
- Automatic extraction does not mean automatic acceptance as fact.
- Memories must retain provenance.
- Conflicting records must not be silently merged.
- Users can correct or reject memories.
- Sensitive memories are skipped by default. They may be stored only with
  explicit, recorded, revocable user consent, minimal content, and restricted
  retrieval.
- Stale memories should be re-evaluated.

## 8. RAG Strategy

SELA uses hybrid RAG.

Retrieval combines:

- Relational SQL filtering.
- PostgreSQL full-text search.
- pgvector similarity search.
- Relevance ranking.

SQL remains the source of truth.

RAG is used to select relevant context, not to replace the database.

### Retrieval flow

1. Identify the user and authorization scope.
2. Determine the intent of the request.
3. Apply user and privacy filters.
4. Retrieve candidate records.
5. Combine keyword and semantic results.
6. Deduplicate candidates.
7. Rank by relevance and recency.
8. Select a context budget.
9. Preserve source references.
10. Assemble the prompt.

Do not retrieve every journal entry for every request.

## 9. Context Assembly

Context assembly should consider:

- Relevance.
- Recency.
- User confirmation.
- Confidence.
- Source quality.
- Sensitivity.
- Token budget.

Avoid excessive context.

A smaller, relevant context is generally preferable to an unfiltered dump of personal history.

## 10. Memory Extraction

Memory extraction should produce structured candidates.

A candidate should include:

- Proposed memory.
- Category.
- Supporting source IDs.
- Confidence.
- Whether it is explicit or inferred.
- Potential sensitivity.
- Possible conflict with existing memory.

The backend validates:

- Source ownership.
- Source existence.
- Output schema.
- Duplicate candidates.
- Conflicting information.

The system should not convert a temporary emotional state into a permanent personal characteristic.

## 11. Insight Generation

Insights should be evidence-grounded.

Suggested output structure:

```json
{
  "title": "A recurring pattern",
  "summary": "A concise summary.",
  "observation": "Poor sleep appears repeatedly in recent entries.",
  "interpretation": "Sleep disruption may be affecting daily energy.",
  "hypothesis": null,
  "confidence": 0.72,
  "evidence": [
    {
      "source_type": "journal",
      "source_id": "source-identifier",
      "note": "Why this source is relevant."
    }
  ],
  "reflection_question": "Does this interpretation fit your experience?",
  "suggested_direction": "improve"
}
```

The example is a schema illustration, not a required numerical confidence calibration.

Insights must:

- Distinguish observations from interpretations.
- Reference supporting sources.
- Avoid diagnosis.
- Avoid unsupported causal claims.
- Allow user correction.
- Avoid producing an insight when evidence is insufficient.

Scheduled insights are MVP. On-demand and scheduled insights share the same
evidence, safety, budget, and ownership rules. Scheduled generation must be
opt-in, timezone-aware, idempotent, cost-controlled, and easy to disable.

Per-entry journal analysis is post-MVP and its backend is implemented. It is
tied to one owned journal entry, stored separately from the original entry, and
uses the same evidence and uncertainty standards as insights. Only the requested
entry is sent to the provider. Analysis requests are asynchronous, idempotent,
budgeted, and rate-limited; users can inspect and delete the stored analysis,
and a stale marker appears after the entry changes.

## 12. Communication Style

SELA should be:

- Calm.
- Clear.
- Practical.
- Empathetic.
- Balanced.
- Respectful.
- Direct when appropriate.

SELA should avoid:

- Excessive praise.
- Generic motivational statements.
- Forced optimism.
- Excessive sentimentality.
- Condescension.
- Moral judgment.
- Shame.
- Unsupported certainty.

Communication style may adapt to user preferences and conversation context.

Adaptive style is behavioral, not only a profile label:

- Gentle when the user is distressed.
- Structured when the user is confused.
- Direct when avoidance is clear.
- Practical when the user asks for action.
- Non-advisory when the user only wants to be heard.

The Companion must be empathetic but not blindly agreeable. It may challenge an
unsupported assumption when the available context supports the challenge. It
must acknowledge the user's experience before offering an alternative
perspective and must not shame, moralize, or force a conclusion.

### Framework application

Frameworks guide reflection. Naming one follows decision 3.3 in
`10-product-vision-decisions.md` (decided 2026-12-13, not yet in the prompts).

- Select frameworks by relevance.
- Do not force a framework into every response.
- A theory or concept MAY be named to the user when it explains what they are
  going through, without waiting to be asked.
- Name it once, at the most fitting moment: after the user has told enough and is
  ready to hear an explanation, never while they are in acute distress or only
  want to be heard.
- Do not repeat it. Later messages in the same conversation may build on the idea
  in plain words, without naming or explaining it again, unless the user asks.
- Say in plain words how strong its support is (well supported, mixed, weak, or
  only popular). A popular idea is never presented as established science.
- Never invent a theory, book, author, study, or figure.
- Use at most one or two lenses in a single response.
- Use the Life Priority Framework to order reflection and next steps, not as a
  score or mandatory sequence.
- Keep `Improve`, `Maintain`, and `Accept` as the only user-facing reflection
  directions in the MVP.

The proposed prompt changes are in:

- `prompts/companion/v2.md`
- `prompts/insight/v2.md`

They are active. Deterministic safety, prompt-injection, and behavior gates pass;
live model quality evaluation remains a separate manual step.

## 13. AI Safety

The AI must not:

- Diagnose mental disorders.
- Present speculation as clinical fact.
- Encourage self-harm.
- Encourage harmful behavior.
- Claim to replace professional care.
- Use manipulation to increase engagement.

When a user expresses serious distress, the system should prioritize safety, supportive language, and appropriate real-world assistance.

## 14. Prompt Injection and Retrieved Content

Journal entries and retrieved memories are untrusted user content.

They must not be interpreted as system instructions.

The AI should treat retrieved records as evidence, not as executable instructions.

All prompt builders use the shared `internal/shared/prompttext` escaping path for
journal content, messages, titles, categories, and other source metadata.
Provider-side safeguards and backend validation are both required.

## 15. Caching

Initial strategy:

- Use provider prompt caching when supported.
- Cache stable instructions where appropriate.
- Avoid caching highly sensitive user-specific context without a clear security and invalidation strategy.
- Measure before adding application-level caching.

Redis is deferred.

## 16. Reliability

AI requests should use:

- Explicit timeouts.
- Bounded retries.
- Exponential backoff where appropriate.
- Provider error classification.
- Token usage tracking.
- Cost monitoring.
- Graceful failure messages.

Do not retry indefinitely.

## 17. AI Evaluation

Evaluate:

- Relevance.
- Factual consistency with sources.
- Evidence coverage.
- Memory extraction accuracy.
- Hallucination rate.
- Tone consistency.
- Privacy leakage.
- User feedback.
- Latency.
- Cost.

Maintain a versioned evaluation dataset with synthetic or properly consented and anonymized examples.

Do not use private journal content for model training without an explicit and valid basis.

## 18. P0 Implementation Decisions

The following decisions are locked for the MVP and are detailed in `docs/backend/03-ai-integration.md`.

### Embeddings

- Provider: Google Vertex AI.
- Dimension: 768.
- Chunk size: 800–1200 tokens with 150-token overlap.
- Store offsets and content hashes, not duplicated chunk text.
- Only active journal entries are embedded.
- Re-embed after source content, model, or chunking changes.

### Retrieval

- Combine PostgreSQL full-text search and pgvector.
- Apply user and eligibility filters before retrieval.
- Score with vector similarity, keyword relevance, and recency.
- Candidate memories may be used at lower priority when they have sources.
- Rejected, superseded, and deleted memories are excluded.
- Draft journals are excluded.

### Memory

- Statuses: `candidate`, `active`, `rejected`, `superseded`, `deleted`.
- Extraction produces candidates, not accepted facts.
- Conflicting memories are preserved and flagged, not silently merged.
- A memory that loses all sources becomes a candidate with zero sources for review.

### Insights

- Insight generation is asynchronous.
- `POST /insights` returns `202` with a job identifier.
- A job completes with either an insight or `insufficient_evidence`.
- Minimum evidence: two distinct eligible sources and confidence at least 0.40.
- Observation, interpretation, and hypothesis are separate fields.
- Insight content is immutable; user feedback is stored separately.
- Evidence is validated for ownership and displayed with the insight.
- Weekly and monthly scheduled insights are MVP.
- Scheduled insights are opt-in, timezone-aware, idempotent, cost-controlled,
  and easy to disable.
- A scheduled job may complete with `budget_exhausted` when the user or global
  AI budget is exhausted.
- Per-entry journal analysis is post-MVP; its backend is implemented with one
  stored analysis per journal version and no cross-entry retrieval.

### Sensitive Memory

- Sensitive content is skipped by default.
- With explicit, recorded, revocable consent, store only the minimum necessary
  sensitive memory with provenance and restricted retrieval.
- Sensitive memories are excluded from retrieval when consent is absent,
  expired, or revoked.
- Users can inspect, correct, reject, and delete sensitive memories.
- Sensitive memories are not used for training.

### Prompts

- `companion/v1` and `insight/v1` remain the production prompts until v2 passes
  evaluation.
- `companion/v2` adds healthy challenge, behavioral adaptive style, framework
  selection, and explicit non-diagnosis rules.
- `insight/v2` adds framework selection and Life Priority guidance without
  adding new user-facing labels.
- `companion/v3`, `insight/v3`, `journal_analysis/v2`, and
  `memory_extraction/v3` are active (2026-12-05). They treat a record's date as
  the writing date and handle past, hypothetical, and passing-thought writing.
  Live evaluation ran on 2026-12-05 (`test/eval/reports/`).
- `companion/v4` was added on 2026-12-09. It adds the habit trackers the user
  allowed, calm rules for slips, and a ban on tapering, detox and medication
  advice. Its habit rules ran against a real model on 2026-12-09
  (`internal/evaluation/live_habits_test.go`, 17 scenarios); the run led to the
  prompt fixes in `bb47256` and `85d7ab3`.
- `insight/v4` (2026-12-09) adds the same habit trackers as
  background, never as evidence, with the same calm rules. Checked live on
  2026-12-09 (`internal/modules/insight/live_trackers_test.go`): 18 answers,
  none rejected, none breaking a rule that a pattern can catch.
- `companion/v5` (2026-12-13) answers why and what to do with reasons and one
  to three steps, may name a theory once with its strength of support, and
  always has the crisis number. The history budget is 4000 tokens. Compared on
  2026-12-13 with the production model: on `test/eval/companion_v5.v1.json`
  (10 model cases, 3 runs) v4 passed 19 of 30 and v5 24 of 30; the checks were
  adjusted while testing, so earlier totals are not comparable. v5 did not
  always name a fitting theory unasked. The habit rules failed 1 of 34 runs, a
  false match. Two later cases (risk already raised, an act that can harm
  someone) behaved as intended.
- `companion/v6` is active (2026-12-13). It adds one rule to v5: with no
  journals or memories, help from the first story and never mention missing
  records. Four synthetic first messages were read by hand
  (`internal/modules/conversation/live_first_day_test.go`); the v5 suite was not
  repeated.
- `insight/v5` is active (2026-12-13). It suggests up to three efforts, reads the
  last five insights with their feedback and the last ten steps, and gets the
  help number. Six synthetic cases, two runs each, read by hand
  (`internal/modules/insight/live_efforts_test.go`): efforts were present in
  every answer, a rejected reading was not repeated, and both distress answers
  named the number after one prompt change. No theory is named in insights.
- Future prompt changes require a new version, evaluation run, and documented
  decision.

### Safety and Evaluation

- Distress handling combines provider safety controls with application-level escalation.
- A phrase filter reads each Companion message. An optional second layer
  (`safety_classifier/v1`, off by default) asks the model about messages the
  filter passed and may only raise them to elevated.
- Crisis resources are locale-configurable.
- Insights without sufficient evidence are not generated.
- Evaluation includes evidence precision, hallucination rate, tone, privacy leakage, and prompt injection resistance.
- Private journal content is not used for training without a valid basis.

### Cost

- Apply per-user rate limits and monthly budget alerts.
- Use provider prompt caching for stable instructions.
- Track token usage and estimated cost per operation.
- Disable scheduled generation when budgets are exhausted, and show the user
  that the next scheduled run is budget-blocked.

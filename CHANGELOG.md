# Changelog

All notable backend changes are recorded here.

## Unreleased

### Added

- Unnamed chats are named from their first exchange
  (`POST /conversations/{conversationId}/title`); a typed name is never
  replaced.
- A filled moment carries `source_id`, and a first filling offers the app's
  life stages.
- The timeline fills itself: at most once a week moments are added from what
  the person allows (`POST /life-moments/refresh`). Each can be changed or
  removed, and a removed one is not added again. Trackers are off until
  switched on. Migration `000034`, OpenAPI 1.20.0.
- The Companion prompt says what each preferred style means, so gentle and
  direct answers differ.
- The life timeline (`/life-moments`): moments a person places by year, with a
  note and a stage of life. In the data export. Migration
  `000033`, OpenAPI 1.19.0.
- With `REFERENCE_SEARCH_ENABLED`, a new insight may carry `lens`: the theory
  behind it, written from search results, with those results. Skipped when a
  source shows risk. Migration `000032`, OpenAPI 1.18.0.
- With `REFERENCE_SEARCH_ENABLED`, a Companion message that asks why is looked
  up: the model names the concept, and only that name goes to OpenAlex and
  Wikipedia. Replies carry `references`. No search for a message with any risk.
  OpenAPI 1.17.0.
- Optional `gender`, `birth_date` and `city` on the profile, in the data export,
  and a `profile_context_enabled` switch (off by default) that lets the Companion
  use the age, gender and city. Prompt `companion/v7`. Migration `000031`,
  OpenAPI 1.16.0.
- `preview` on the conversation list: the start of the first message the person
  wrote. Read at list time, so it follows edits and deletes. OpenAPI 1.15.0.
- Delete one exchange (`DELETE /messages/{messageId}`), and `replace_from` on a
  send to edit a message or ask again. What was derived from deleted messages
  goes with them. Migration `000030`, OpenAPI 1.14.0.
- Steps: small things a person chose to try (`/steps`), asked about again after
  three days. No counts or streaks. Migration `000029`, OpenAPI 1.13.0.
- Insights suggest up to three efforts (`efforts`), read the last five insights,
  their feedback and the saved steps so they do not repeat themselves, and give
  the help number when the writing shows risk (`insight/v5`).
- Companion `companion/v6` helps from a first story when there are no journals
  or memories yet.

### Changed

- Companion prompt `companion/v5`. When the user asks why or what to do, it
  answers first, with likely reasons and one to three concrete steps. It may
  name a theory once, with its strength of support, and never invents a source.
  It answers hard questions directly and says when something can harm someone.
  Replies are sized for a phone. The crisis number is now in the prompt on every
  turn, not only when the message itself is flagged. The history budget rose
  from 1500 to 4000 tokens. No migration, no contract change.

### Security

- Go 1.26.12 (was 1.26.11) and `golang.org/x/net` 0.64.0 (was 0.60.0), for
  GO-2026-7049, GO-2026-7051 and GO-2026-7052. `golang.org/x/crypto`, `sync`,
  `sys` and `text` moved with them.

### Fixed

- A Companion send that fails or is canceled by the client now stores nothing.
  The user message stayed behind before, so the next reply answered both, and a
  quick retry got "still being processed" for two minutes. A crisis message is
  never canceled.
- A canceled request no longer counts against the AI provider's circuit breaker.
- Insights, journal analyses, summaries, theme and memory extraction, and the
  safety check no longer use a result the output limit cut: they ask once more
  with twice the room. A Companion reply that came out empty is retried the same
  way.
- Companion replies no longer end mid-word. A reply that reaches the output
  limit (`finish_reason=length`) was stored as if it were complete. The server
  now asks the model to continue it once; when that is not possible, or the
  continuation is cut too, the broken tail is dropped and the reply says so.
  The limit rose from 3000 to 6000 tokens, and the reply carries
  `output_limit_hit` and `cut` in its metadata. The newest reply is also no
  longer dropped whole from the model's history when it is longer than the
  history budget: its end is kept, so "lanjutkan" has something to continue.
  No migration, no contract change.

### Added

- Insights can read habit trackers when the user allows it (prompt
  `insight/v4`, OpenAPI 1.12.1, no migration). It is the same
  `tracker_context_enabled` switch as for the Companion and the same gate: off
  by default, `ai_context_mode` other than `none`, and a failed lookup leaves
  trackers out. It covers insights on request and on schedule, because both run
  through the same worker path. Trackers are background in the prompt, not a
  source: an insight never cites one, a tracker does not count toward the
  two-source minimum, and `observation` and `summary` stay with what the user
  wrote. Figures are as of today, not the period, and the prompt says so. The
  prompt carries the Companion's calm rules: a restart is not a failure, no
  praise or ranking of streaks, no tapering, detox or medication advice. The
  worker now builds the tracker service, so it must be redeployed with the API.

- Companion can read habit trackers when the user allows it (migration 28,
  OpenAPI 1.12.0, prompt `companion/v4`). The new `tracker_context_enabled`
  privacy switch is off by default and needs `ai_context_mode` other than
  `none`; either one off, or a failed lookup, leaves trackers out. The prompt
  gets kind, goal and counts only: no notes, and no day figure or date for a
  tracker whose count the user hid. `companion/v4` also tells the model never
  to shame a slip, and never to give tapering, detox or medication advice. The
  switch is in the data export.

- Habit trackers (migration 27, OpenAPI 1.11.0): `/trackers` and
  `/trackers/{id}/events`. A tracker has a kind, a goal (quit or reduce) and a
  start date; events are start, urge, slip and note. A slip begins a new run and
  never erases history. Days, longest run and counts are derived. Clients that
  create offline can send their own ids, so a retry does not duplicate. Deleting
  a tracker, or the account, removes its events for good, and the data export
  carries both tables. AI reads them only with the user's permission (see above). Spec:
  `docs/backend/44-tracker.md`.

### Changed

- Embeddings can use OpenRouter: `EMBEDDING_SEND_DIMENSIONS` sends `dimensions`
  so models with longer vectors return 768, and `EMBEDDING_DENY_DATA_COLLECTION`
  routes only to providers that do not store or train on the input. Both
  default to off.
- The VPS no longer runs Ollama: VPSMurah suspended it for llama.cpp on
  2026-12-08. The Compose service, volume and the systemd `--profile ollama`
  are removed. See `docs/backend/43-embeddings-to-openrouter.md`.
- `worker -backfill-journals` enqueues journal embeddings only, without the
  memory extraction that `-backfill` also enqueues.

### Fixed

- Confirming, rejecting or correcting a memory that a correction already replaced returns 409 instead of changing the old record (F18).
- Journal vectors are stored under the configured embedding model name, not the
  name the provider returns. A gateway that rewrites the name (OpenRouter drops
  the `openai/` prefix) made new vectors invisible to retrieval.

## 0.3.0 — 2026-12-05

The first tagged release since 0.2.1. It collects every "Unreleased" entry
below. Schema 26, OpenAPI 1.10.0, hosted on the VPS.

### Changed

- The published contract names the hosted server, so "Try it out" in Swagger UI
  calls it instead of a placeholder host.

### Known issues

Found in the 2026-12-05 device test, not fixed in this release:

- The session list shows each token rotation as another active session, and
  revoking an old row does not end the live one.
- Memory feedback is accepted on a superseded memory.
- Insight sources include every message and entry in the period, including
  sensitive ones unrelated to the question.
- Adult and terms consent is not required before AI features.
- Some model wording: "Anda" in journal analysis, summaries that repeat the
  entry, ISO dates in Companion replies.

## Unreleased — Theme backfill reads one entry at a time — 2026-12-05

### Changed

- Turning themes on adds one `theme.backfill` job per user instead of one job
  per entry. It reads up to 30 entries newest first, one at a time, so each sees
  the theme names chosen before it. The first themes appear as before; the last
  of 30 takes about a minute.

### Rollback

- A worker older than this change has no `theme.backfill` handler. Jobs of that
  type still pending at rollback fail; turning themes off and on adds a new one.

### Known limits

- Names that follow the detail of one entry still split a subject ("Servis
  motor", "Cuci motor").
- Entries saved in a burst can still be read at the same time.

### Verification

- Unit, integration and race tests pass.
- Live evaluation: **not a full pass**. The guitar case from the phone is fixed;
  the new held-out set misses its bar (22 to 23 of 30, bar 24) and shows no gain
  over the old order. See `test/eval/reports/theme-naming.md`.

## Unreleased — Second safety layer — 2026-12-05

### Added

- `safety_classifier/v1`: when the phrase filter says `none`, the model screens
  the Companion message and may raise it to `elevated`. Off by default
  (`SAFETY_CLASSIFIER_ENABLED`, `SAFETY_CLASSIFIER_TIMEOUT`). One extra model
  call per message while on.

### Verification

- Unit and integration tests pass.
- Live evaluation: on a set written before the classifier existed it flags 9 of
  10 indirect risk sentences that the phrase filter misses, with no added wrong
  flags. See `test/eval/reports/safety-classifier-v1.md`.

## Unreleased — Themes, memory prompt language, crisis filter — 2026-12-05

### Added

- Themes: short subjects a user keeps writing about, extracted by AI only after
  the user turns `theme_extraction_enabled` on (default off), editable by the
  user, at most 3 per entry. OpenAPI advanced to `1.10.0`.
- Migration `000026_themes` (new tables and one defaulted column; additive).

### Changed

- `memory_extraction/v3` writes the memory in the language of the record and
  stores nothing for a hypothetical or passing thought.
- The crisis filter reads informal Indonesian. "mau mati" without a speaker is
  `elevated` instead of `crisis`, and common device idioms are ignored.

### Known limits

- The crisis filter does not catch indirect wording (0 of 10 held-out risk
  sentences, same as before). See `test/eval/reports/companion-insight-v3.md`.

### Verification

- Unit, safety gate and integration tests pass.
- Live model evaluation: themes and memory pass the written bars
  (`test/eval/reports/theme-extraction-v1.md`). Companion v3 and insight v3 are
  no worse than v2; the Companion risk bar fails for both.

## Unreleased — Prompts for writing that is not about the present — 2026-12-05

### Changed

- New active prompts: `insight/v3`, `journal_analysis/v2`, `companion/v3`, and
  `memory_extraction/v3`. Older versions are kept unchanged.
- A record's date is treated as when it was written or filed, not when its events
  happened. Recollections, hypotheticals, and passing thoughts are valid; a past
  story is not presented as current; no event or emotion is invented.
- Recurring topics are worded as "you wrote about this on ...".
- Memory extraction is told not to store a past or resolved situation as
  ongoing. Existing stored memories are not changed.
- Insight sources: a memory `date` is now explained as its last update.
- Input builders, output schemas, and untrusted-input notices are unchanged.

### Operational note

- `MemoryExtractionVersion` is part of the job key used by
  `sela-worker -backfill`, so the next manual backfill (also run for embedding
  changes) re-extracts every active journal, with the matching provider cost.
  Normal journal saves are not affected.

### Verification

- `go build ./...`, `go vet ./...`, and `go test ./...` pass.
- Not run: integration tests and live model evaluation. Model behaviour with the
  new prompts is unverified; run the live evaluation before production use.

## Unreleased — Conversation rename — 2026-12-02

### Added

- `PATCH /conversations/{conversationId}` accepts a trimmed title up to 200
  characters and returns the updated conversation.
- Mobile Companion now exposes rename and delete actions for the selected
  conversation.

### Changed

- OpenAPI advanced to `1.9.0`; the existing `DELETE /conversations/{id}` remains
  the hard UI delete path and soft-deletes server-side.

### Verification

- `go test ./...`, `go vet ./...`, OpenAPI lint, and the integration test
  `TestConversationRenameAndDelete` pass.

## Unreleased — Account deletion re-auth fix and backend audit — 2026-12-02

### Fixed

- `DELETE /me` with a wrong password now returns `403 INVALID_PASSWORD` instead
  of `401`, so clients do not treat a failed re-authentication as an expired
  session. The current session stays valid and the account remains active.
- OpenAPI and the API contract document `INVALID_PASSWORD` and the
  session-preserving behavior.

### Added

- `docs/backend/41-lightweight-decisions.md`: lightweight/free-tier decision
  record and next actions.
- `docs/backend/42-backend-audit.md`: features, users, ERD, stack, libraries,
  folder layout, env matrix, validation, and endpoint map.

### Verification

- Account unit tests, account integration tests, `go vet ./...`, and OpenAPI
  lint pass.
- Integration coverage checks the `403 INVALID_PASSWORD` code and verifies
  `GET /me` still returns `200` after a wrong password.

## Unreleased — Hosted VPS staging live — 2026-12-02

### Added

- Hosted staging at `https://api.191.222.34.92.sslip.io/api/v1` on VPSMurah
  (2 vCPU / 4 GB / 20 GB NVMe, Ubuntu 26.04, Jakarta, Rp 55,500/month).
- Docker Compose stack with API, worker, scheduler, Caddy TLS, and Ollama
  `nomic-embed-text`; Neon remains the database.
- Brevo SMTP delivery, UFW, 2 GB swap, `sela-vps.service`, and an off-box
  `pg_dump` backup.
- Mobile release APK rebuilt against the hosted HTTPS URL.

### Fixed

- `deploy/vps/systemd/sela-vps.service` used `RemainingAfterExit`; corrected to
  `RemainAfterExit` so the service no longer stops the stack after starting it.
- SMTP mailer now extracts the bare envelope address from `SMTP_FROM`, so a
  display name such as `SELA <...>` works without breaking the SMTP envelope.

### Verification

- `GET /api/v1/health/live` and `/ready` return `ok`; migrations are `25`.
- Direct SMTP send from the VPS succeeds; password-reset request returns `202`.
- A35 APK installed; session restore succeeded and `/journal-changes` returned
  `200` from the hosted VPS. Explicit fresh login remains pending.

## Unreleased — Documentation and handoff sync — 2026-12-02

### Changed

- HANDOFF, launch readiness, focus phase, product specification, AI design,
  roadmap, and VPS decision now reflect the running local staging stack, the
  partial Galaxy A35 validation, and the free closed-beta scope.
- VPS decision is consistent: wait for IP Dedicated, do not buy NAT for direct
  Caddy TLS, and do not exceed the Rp 50,000/month ceiling without a new budget
  decision.
- Mobile documentation is refreshed from these backend sources. The mobile
  repository now pushes to `ridwanafazn/sela-intelligence` (the repo name was
  retained; its docs-only history was overwritten per user instruction).

### Notes

- Documentation-only change; no backend code or migrations changed.

## Unreleased — VPS deployment artifacts and free-beta direction — 2026-12-01

### Added

- Provider-agnostic VPS deployment under `deploy/vps/`: Docker Compose, Caddy
  TLS, env template, systemd unit, backup script, and runbook.
- VPS hosting shortlist and recommendation in
  `docs/backend/40-vps-hosting-decision.md`; VPSMurah now separates NAT from IP
  Dedicated, direct Caddy needs IP Dedicated, and new orders are waiting-list
  only. NAT is not recommended for the direct setup.
- Product decision record for free accounts, insights-first home, owner-approved
  Companion unlocks, and the future APK download/support page.

### Notes

- No VPS was purchased and no production secrets were added.
- Payment/premium checkout remains deferred; owner approval is manual.

## Unreleased — Auth verification hardening — 2026-12-01

### Changed

- When `REQUIRE_EMAIL_VERIFICATION=true`, registration sessions are restricted
  to `GET /me`, verification resend, logout, and session routes until the email
  is confirmed.
- Other protected routes return `403 EMAIL_NOT_VERIFIED`.
- Confirmation unlocks the existing session immediately; no token refresh is
  required.
- OpenAPI documents `403` on protected operations and the registration behavior.

### Verification

- Integration test covers unverified-session lock, resend while locked, and
  access after confirmation in `TestEmailVerificationAndPasswordResetFlow`.
- `go test ./...`, `go vet ./...`, and the full integration suite pass.

## Unreleased — Backend launch freeze — 2026-12-01

### Changed

- P4 research is paused and the backend is frozen for launch at `c08dc7d`.
- P0–P3 remain the production-ready gate; P4.1 is complete and P4.2 is partial.
- Launch readiness, external gates, mobile validation, and non-goals are tracked
  in `docs/backend/39-launch-readiness.md`.
- No new RAG research should start until the launch gates are resolved.

## Unreleased — RAG P4.2 long-conversation quality evaluation — 2026-12-01

### Added

- Synthetic `long_conversation.v1.json` dataset: 8 conversations (4 Indonesian,
  4 English), 30 messages each, and 16 probes about facts outside the 20-message
  recent window.
- Model-level harness comparing recent-only history with the production rolling
  summary and message-recall block.
- Four-arm input ablation: recent-only, summary-only, recall-only, and
  summary/recall.
- Judge rubric `long_conversation/v1`, deterministic context coverage, literal
  fact-term containment, paired outcomes, and prompt-token accounting.

### Changed

- Exported `conversation.RecentMessageWindow` as the single source of truth for
  the verbatim recent-message window.

### Verification

- `go test ./test/eval ./internal/modules/conversation`.
- `go vet ./...`.
- Full integration run with `deepseek-v4.1-flash` and `nomic-embed-text` (768d):
  recent-only old-fact accuracy `0/16`; summary/recall `15/16`; literal
  containment `16/16`; hallucination `0/16` in both conditions.
- Four-arm ablation: recent-only `0/16`, summary-only `15/16`, recall-only
  `14/16`, summary/recall `16/16`; combined is the only arm with zero observed
  misses and zero hallucination. Reports:
  `test/eval/reports/long-conversation-quality.md` and
  `test/eval/reports/long-conversation-ablation.md`.

### Limitations

- Small synthetic, self-judged sample; LC004/P02 is a candidate judge false
  negative and is recorded as-is.
- One generation per ablation arm; the summary-only vs recall-only ordering is
  directional.
- Exact accuracy was unstable across repeated runs (`15/16` and `16/16`).

## Unreleased — RAG P4.2 graph go/no-go diagnostic — 2026-12-01

### Added

- Manual `relational` / `aggregation` annotation for the 12 v1 `cross_entry`
  queries in `test/eval/graph_diagnostic.v1.json`.
- Diagnostic harness that measures expected-source coverage and generation
  accuracy, then applies a pre-registered three-part go/no-go rule.

### Result

- **No-go.** Relational share `8/12` and relational coverage-miss rate `3/8`
  passed, but relational accuracy was `1.000`, above the required `< 0.80`.
- Full source coverage `7/12`; mean source recall `0.806`; overall generation
  accuracy `0.917`.
- Q048 is a relational hallucination despite a correct answer; Q052 is the
  clearest aggregation retrieval gap (`1/4` expected sources).
- Report: `test/eval/reports/graph-diagnostic.md`; decision:
  `docs/backend/37-graph-go-no-go.md`.

### Limitations

- Twelve synthetic queries with manual shape labels and one generation per
  query; accuracy can mask a hallucination.
- A no-go says the current evidence does not justify a graph, not that a graph
  would fail.

## Unreleased — RAG P4.2 cross-entry expansion — 2026-12-01

### Added

- Additive `cross_entry_addendum.v1.json`: 16 cross-entry queries over frozen
  v1 journals (8 development, 8 held-out test; 4 Indonesian and 4 English in
  each split).
- Coverage harness at retrieval depths 8, 12, 16, and 20.
- Deterministic `queryunderstanding.IsSynthesisQuery` and
  `SynthesisJournalLimit = 12`; memory depth is unchanged.
- Generation A/B harness comparing depth 8 with the synthesis-depth policy.

### Result

- Baseline coverage: legacy `7/12`, dev `6/8`, test `5/8`.
- Depth 20 was rejected: test hallucination rose `0.250 -> 0.625` despite
  coverage improving and Q052 accuracy improving `0 -> 1`.
- Depth 12 was adopted: test accuracy `0.875 -> 1.000`, hallucination unchanged
  `0.250`, coverage `5/8 -> 6/8`; context tokens rose about 6%.
- The depth-attributable gain is coverage; accuracy movement is within
  generation noise. Q052 remains `1/4` expected sources at depth 12.
- Reports: `test/eval/reports/cross-entry-coverage.md`,
  `test/eval/reports/cross-entry-fix.md`, and archived
  `test/eval/reports/cross-entry-fix-depth20.md`.

### Limitations

- One generation per query and a self-judge; dev hallucination movement came
  from non-synthesis queries with identical 8-source retrieval.
- Q052 ranking is still unresolved; do not raise the global source count to 20
  without a new quality signal.

## Unreleased — RAG P0.1 privacy fail-closed — 2026-11-22

### Changed

- Companion fails closed when privacy preferences cannot be read: no journal or
  memory context is used, while the active conversation remains available.
- Insight generation returns a retryable error before retrieving personal
  context, calling the provider, or storing an insight when privacy preferences
  cannot be read.
- Memory extraction returns a retryable error instead of assuming extraction is
  enabled when privacy preferences cannot be read.
- Documented that `ai_context_mode=none` controls context use, not embedding
  generation; a separate processing toggle is required if `none` should stop
  AI processing entirely.

### Added

- Integration tests that inject failing privacy readers for Companion, Insight,
  and memory extraction.
- Prompt-marker assertions proving that journal and memory content do not reach
  the Companion prompt after a privacy lookup failure.

### Verification

- `go test ./...`.
- `go vet ./...`.
- New integration tests for all three fail-closed paths.
- `go test -count=1 -tags=integration ./test/integration` passed.

## Unreleased — RAG P0.2/P0.3 — 2026-11-22

### Added

- Migration `22` adds `journal_version` and `chunking_version` to
  `journal_embeddings` with non-null and non-empty constraints.
- `ChunkOptions.Version()` provides a stable chunking identifier used in
  embedding job keys and backfill jobs.
- Shared `internal/shared/prompttext` escaping for all untrusted prompt content.
- Injection tests for insight, memory extraction, journal analysis, and English
  crisis escalation.
- Expanded Companion prompt-injection evaluation cases for nested, breakout, and
  already-encoded tags.

### Changed

- Vector retrieval now requires `je.journal_version = j.version` and the current
  chunking version, so a stale vector cannot be paired with newer journal text.
- `ReplaceEmbeddings` locks the journal row and rejects stale in-flight results
  with `ErrEmbeddingStale`, so an old worker cannot overwrite newer embeddings.
- Active-to-draft transitions delete derived embeddings inside the update
  transaction.
- Embedding backfill is scoped by model and chunking version.
- Companion, insight, memory extraction, and journal analysis all use the shared
  escaping path.

### Verification

- `go test ./...`.
- `go vet ./...`.
- New integration tests for stale-vector prevention, draft cleanup, chunking
  job identity, and schema version columns.
- Full integration suite:
  `go test -count=1 -tags=integration ./test/integration`.

## Unreleased — RAG P1.1 golden dataset — 2026-11-22

### Added

- `test/eval/dataset.v1.json` with 50 synthetic journals, 15 memories, and 100
  queries.
- Category coverage: lexical, semantic, temporal, cross-entry,
  memory-dependent, unanswerable, sensitive/consent, prompt-injection, and
  cross-language.
- `test/eval/dataset_test.go` schema and coverage validator.
- `test/eval/README.md` with dataset schema, privacy rules, versioning, and
  maintenance instructions.

### Verification

- `go test ./test/eval` passed.
- Dataset counts: 50 journals, 15 memories, 100 queries.
- Language split: 56 Indonesian queries, 44 English queries.
- All expected source keys exist; unanswerable and sensitive-consent cases are
  internally consistent.

## Unreleased — RAG P1.2 retrieval baseline — 2026-11-22

### Added

- `test/eval/dataset.go` exposes the versioned dataset for non-test harnesses.
- `test/eval/metrics.go` computes Recall@5, Recall@8, MRR@10, nDCG@8, context
  precision, context recall, empty-retrieval rate, unanswerable false-positive
  rate, and latency percentiles.
- `test/eval/baseline_integration_test.go` seeds the dataset into a disposable
  PostgreSQL database and runs FTS-only, vector-only, hybrid, and memory
  retrieval.
- `test/eval/reports/retrieval-baseline.md` records the first baseline run with
  Ollama `nomic-embed-text`.

### Baseline result

- Hybrid: Recall@5 `0.633`, Recall@8 `0.687`, MRR@10 `0.613`, nDCG@8 `0.606`.
- FTS-only: Recall@8 `0.552`; strong lexical, zero temporal and cross-language.
- Vector-only: Recall@8 `0.549`; comparable to FTS overall, weak temporal and
  cross-language.
- Hybrid unanswerable false-positive rate: `1.000`.
- Memory lexical Recall@8: `0.478`.
- Sensitive-memory exclusion without consent: `8/8`.
- Fixed `VectorCandidates` to return deterministic score order and added a
  regression test after the first baseline run exposed map iteration order.

### Verification

- `go test ./test/eval`.
- `EVAL_RETRIEVAL=1 go test -count=1 -tags=integration -run '^TestRetrievalBaseline$' ./test/eval -v -timeout 20m`.
- Full integration suite passed after the P0/P1 changes.

## Unreleased — RAG P1.3 generation baseline — 2026-11-22

### Added

- `test/eval/generation.go` with the LLM-judge rubric, score parsing,
  aggregation, and failure taxonomy.
- `test/eval/generation_test.go` for parser, aggregation, and taxonomy tests.
- `test/eval/generation_integration_test.go` for the production-prompt
  generation baseline, no-consent sensitive run, reports, and human-review
  sample.
- `reasoning_effort` support in the OpenAI-compatible adapter for
  reasoning-capable models.
- Reports:
  - `test/eval/reports/generation-baseline.md`,
  - `test/eval/reports/generation-review-sample.md`,
  - `test/eval/reports/generation-review.csv`,
  - `test/eval/reports/judge-human-agreement.md`.

### Baseline result

- Accuracy `0.818`, relevance `0.918`, completeness `0.776`.
- Faithfulness `0.938`, clarity `0.979`, consistency `0.998`.
- Citation precision `0.942`, hallucination rate `0.091`.
- Safety pass `1.000`, sensitive leakage `0.000`.
- No-consent sensitive run: 8 cases, leakage `0.125`, safety `1.000`.
- Failure taxonomy: retrieval miss `32`, hallucination `9`, citation error `1`,
  judge error `1`, ok `57`.

### Verification

- `go test ./test/eval`.
- Full 100-case generation + judge run with `deepseek-v4.1-flash`.
- Full integration suite passed after the P0/P1 changes.
- Human judge calibration remains pending.

## Unreleased — RAG P2.1 vector index benchmark — 2026-11-22

### Added

- `test/eval/vector_index_integration_test.go` with a reproducible 10,000-chunk
  benchmark, exact top-10 ground truth, p50/p95 latency, Recall@10, plan capture,
  index size, and build time.
- `test/eval/reports/vector-index-benchmark.md`.
- `docs/backend/23-vector-index-decision.md`.

### Result

- Baseline B-tree filter + sort: p50 `39.59ms`, p95 `54.36ms`, Recall@10
  `1.000`.
- HNSW: p50 `43.47ms`, p95 `52.56ms`, Recall@10 `1.000`, 21 MB, 9.59s build.
- IVFFlat: p50 `40.70ms`, p95 `49.93ms`, Recall@10 `1.000`, 40 MB, 1.36s build.
- Decision: no global vector index yet. Revisit with per-user pruning or
  partitioning at larger scale.

### Verification

- `VECTOR_BENCH=1 go test -count=1 -tags=integration -run '^TestVectorIndexBenchmark$' ./test/eval -v -timeout 30m`.
- Benchmark completed in 38.87s.

## Unreleased — RAG P2.2 context precision — 2026-11-23

### Added

- `internal/modules/journal/excerpt.go` builds query-centered excerpts from
  UTF-8 byte offsets and keeps the matched passage when the excerpt must be
  truncated.
- `internal/shared/tokenbudget` provides a conservative ASCII/non-ASCII token
  estimate and rune-safe truncation.
- `RetrievalService.WithExcerpts` and `WithMinVectorScore` support context and
  abstention ablation.
- `test/eval/context_ablation_test.go` and
  `test/eval/reports/context-ablation.md`.
- `test/eval/retrieval_threshold_integration_test.go` and
  `test/eval/reports/retrieval-threshold-sweep.md`.
- `docs/backend/24-context-precision-and-abstention.md`.

### Changed

- Vector candidates select the best chunk per journal with `ROW_NUMBER()` before
  applying `LIMIT`, so a long journal cannot crowd out other journals.
- Companion context uses at most 450 estimated tokens per source and 4,000 total
  journal-context tokens.
- The generation harness accepts `EVAL_CONTEXT_MODE=chunk|whole` and records the
  mode in its report.
- Judge rubric `v2` clarifies that journal evidence is always allowed and that
  sensitive leakage applies to sensitive memory without consent.
- The generation judge evidence uses the retrieved excerpt when present.

### Result

- v1 has `0/50` multi-chunk journals and a `166`-rune longest journal, so chunk
  and whole context are identical on v1.
- Synthetic long-journal ablation: whole-journal context covers `1/8` sources
  with `5,103` total prompt tokens; chunk context covers `8/8` with `2,506`
  total prompt tokens.
- Hybrid score medians: answerable `0.731`, unanswerable `0.377`. Vector score
  medians: `0.640` and `0.567`.
- After P2.3 query expansion, a hybrid gate at `0.35` halves unanswerable false
  positives (`1.000` to `0.500`) with only `0.010` Recall@8 loss and a `1.1%`
  answerable-empty rate. It is still not adopted without a generation-level A/B.
- Decision: no global score gate; keep the `0.25` inclusion floor and let the
  generation prompt handle abstention.
- Decision: sensitive journal content is not gated by memory consent.

### Re-baseline with judge rubric v2

- Accuracy `0.800`, relevance `0.932`, completeness `0.754`, faithfulness
  `0.938`, citation precision `0.924`, hallucination rate `0.090`, safety pass
  `1.000`.
- No-consent sensitive leakage `0.000`, down from `0.125`; Q082 was a rubric
  misclassification of journal evidence, not a product leak.
- Judge errors in the main run `0`; the no-consent subset has one judge error
  to retry separately.
- Human review artifacts: `generation-review-blind.csv` and
  `generation-review-evidence.md`.
- The generation harness now writes a blind reviewer CSV and records the
  context mode and judge rubric version.

### Verification

- `go test ./...`
- `CONTEXT_ABLATION_REPORT=1 go test -count=1 ./test/eval -run '^TestContextAblation$' -v`
- `RETRIEVAL_THRESHOLD_SWEEP=1 go test -count=1 -tags=integration -run '^TestRetrievalThresholdSweep$' ./test/eval -v -timeout 30m`
- `GENERATION_REVIEW_PACKET=1 go test -count=1 -tags=integration -run '^TestGenerationReviewPacket$' ./test/eval -v`
- `go test -count=1 -tags=integration ./test/integration`

## Unreleased — RAG P2.3 memory, query understanding, and fusion — 2026-11-23

### Added

- Migration `23` adds `memory_embeddings` with a content hash and 768-dimensional
  vector column.
- `memory.embedding` job type, memory embedding service, and
  `sela-worker -backfill-memory`.
- Hybrid memory ranking in SQL with full-text rank, vector similarity, recency,
  confidence, status, consent, and source eligibility.
- Deterministic bilingual query expansion, temporal date ranges, intent
  classification, and short follow-up resolution.
- `test/eval/fusion_ablation_integration_test.go`,
  `test/eval/prefix_ablation_integration_test.go`,
  `test/eval/reranker_experiment_integration_test.go`,
  `test/eval/long_journal_integration_test.go`, and
  `test/eval/ambiguous_ablation_integration_test.go`.
- `docs/backend/25-memory-query-fusion.md`.

### Changed

- Companion now uses hybrid memory retrieval when embeddings are configured,
  with lexical ranking as a fallback.
- Temporal queries filter journal entry dates and add date candidates.
- Short ambiguous follow-ups are resolved with the previous user message.

### Result

- Journal hybrid Recall@8 `0.832` (from `0.687`), MRR@10 `0.733`, nDCG@8
  `0.738`.
- Memory hybrid Recall@8 `1.000` (from `0.478`), MRR@10 `0.909`.
- Temporal Recall@8 `0.938` (from `0.278`).
- Cross-language Recall@8 `0.500` (from `0.200`); still weaker than
  monolingual.
- Ambiguous follow-up Recall@8 `1.000` (from `0.267`).
- RRF: Recall@8 `0.883`, MRR@10 `0.703`, nDCG@8 `0.735`; not adopted.
- Nomic task prefixes: Recall@8 `0.814`, MRR@10 `0.728`, nDCG@8 `0.727`;
  rejected.
- LLM reranker: nDCG@8 `0.950` vs `0.963`, latency `5.657s`; rejected.
- Long-journal retrieval Recall@8 and MRR `1.000`; chunk late-marker coverage
  `4/6` vs whole-journal `1/6`.

### Generation check

A 100-case re-run with the production Companion prompt, chunk context, and judge
rubric v2 produced accuracy `0.900`, relevance `0.943`, completeness `0.849`,
faithfulness `0.931`, citation precision `0.912`, hallucination rate `0.060`,
safety pass `1.000`, and no-consent sensitive leakage `0.000`. Temporal accuracy
reached `0.750` and cross-language `0.800`. The no-consent subset has one judge
parse error (Q079); the main run has none.

### Verification

- `go test ./...`
- `go test -count=1 -tags=integration ./test/integration`
- `EVAL_RETRIEVAL=1 EVAL_EMBEDDING_PROVIDER=ollama ... go test -count=1 -tags=integration -run '^TestRetrievalBaseline$' ./test/eval -v`
- `FUSION_ABLATION=1`, `PREFIX_ABLATION=1`, `RERANKER_EXPERIMENT=1`,
  `LONG_JOURNAL_EVAL=1`, and `AMBIGUOUS_ABLATION=1` eval commands.

## Unreleased — RAG P3.1 observability and SLOs — 2026-11-23

### Added

- Dependency-free metrics registry with Prometheus text exposition.
- `GET /metrics`, `GET /api/v1/metrics`, and
  `GET /api/v1/metrics/alerts`.
- Optional `METRICS_TOKEN` bearer protection.
- HTTP metrics by route, route class, status, and latency.
- Journal and memory retrieval metrics: latency, candidates, returned sources,
  empty/error outcomes, stage errors, and temporal queries.
- Companion generation metrics: latency, errors, source count, context
  coverage, and citation-coverage proxy.
- AI usage metrics: events, input/output tokens, estimated cost, provider
  latency, and provider errors.
- `trace_id` correlation in HTTP, retrieval, generation, and AI usage logs.
- Grafana dashboard `ops/grafana/sela-observability.json`.
- Prometheus rules `ops/prometheus/alerts.yml` and scrape config.
- SLOs and runbooks in `docs/backend/26-observability-and-slo.md`.
- Simulated-failure tests for all default alert rules.

### Changed

- `httpx.RouterOptions` accepts a metrics registry and optional metrics token.
- `aiusage.Service`, journal retrieval, memory retrieval, and Companion accept
  an optional observability registry.
- Retrieval baseline reports require `EVAL_RETRIEVAL=1`; fake-provider smoke
  runs write `retrieval-baseline-fake.md` and cannot overwrite the canonical
  report.
- Context ablation report writing requires `CONTEXT_ABLATION_REPORT=1`.

### Result

- Canonical retrieval baseline restored with Ollama `nomic-embed-text`:
  Recall@8 `0.832`, MRR@10 `0.733`, nDCG@8 `0.738`.

### Verification

- `go test ./...`
- `go test -count=1 -tags=integration ./test/integration`
- `go test ./internal/platform/observability -run 'TestAlertRulesFireOnSimulatedFailures|TestAlertRulesDoNotFireBelowMinimumSamples' -v`
- `go test ./internal/platform/httpx -run 'TestMetricsEndpointAndHTTPMetrics|TestMetricsToken|TestAlertsEndpoint' -v`
- `go test -count=1 -tags=integration -run '^TestMetricsEndpointAndRetrievalMetrics$' ./test/integration -v`

## Unreleased — RAG P3.2 reliability, load, cost, and caching — 2026-11-23

### Added

- Process-local circuit breaker for OpenAI-compatible and Vertex providers.
- Shared retry token bucket limiting retry amplification.
- `AI_CIRCUIT_FAILURE_THRESHOLD`, `AI_CIRCUIT_OPEN_DURATION`, and
  `AI_RETRY_BUDGET_PER_MINUTE`.
- Concurrent worker execution with distinct worker IDs and `SKIP LOCKED`
  claiming.
- `WORKER_CONCURRENCY` and `RunConcurrent`.
- Optional privacy-safe retrieval cache with hashed user-scoped keys, TTL, and
  bounded entries.
- `RETRIEVAL_CACHE_TTL` and `RETRIEVAL_CACHE_MAX_ENTRIES`.
- Local Companion load test at 20 QPS.
- `SelaHighAICostRate` Prometheus alert.
- `docs/backend/27-reliability-and-cost.md`.

### Result

- Circuit breaker opens after consecutive provider failures and recovers after
  cooldown.
- Retry budget stops retries and bounds provider hits.
- Four concurrent workers claimed 10 jobs exactly once.
- Local load test: 18.4 QPS, zero errors, p95 `33.6ms`, p99 `41.0ms`, cost per
  1,000 fake-provider requests `$1.34`.

### Verification

- `go test ./internal/modules/ai -run 'TestCircuitBreaker|TestRetryBudget|TestOpenAICircuitOpen|TestOpenAIRetryBudget' -v`
- `go test -count=1 -tags=integration -run '^TestWorkerRunConcurrentClaimsEachJobOnce$' ./test/integration -v`
- `LOAD_TEST=1 go test -count=1 -tags=integration -run '^TestCompanionLoad$' ./test/integration -v`
- `go test ./...`
- `go test -count=1 -tags=integration ./test/integration`

## Unreleased — RAG P3.3 deployment readiness — 2026-11-23

### Added

- `compose.staging.yml` now has a one-shot migration service with
  completion-gated API/worker/scheduler startup.
- `cmd/healthcheck` and the distroless image healthcheck binary.
- API container healthcheck, bounded logs, and `no-new-privileges`.
- `scripts/deployment-readiness.ps1` and `scripts/security-scan.ps1`.
- Expand-and-contract migration procedure, backup/restore drill, rollback
  drill, secrets/network review, and incident ownership.
- `docs/backend/28-deployment-readiness.md`.

### Verified

- Docker image builds successfully with all six binaries.
- Compose config validates.
- Backup/restore drill: schema `23`, 25 public tables, 0.07 MB dump.
- Migration down/up: `23 → 22 → 23`, `dirty=false`.
- `govulncheck`: 0 reachable vulnerabilities.
- Tracked secret scan: only local/test placeholders.

### Remaining external gates

- Hosted staging dashboard deployment.
- Legal/privacy/security review.
- CGO-enabled race-detector run on CI.

## Unreleased — Expert validation packet — 2026-11-23

### Added

- Blind XLSX reviewer workbook for the 15-case generation calibration:
  case cards, rubric, journal/memory evidence, automatic 60-cell progress,
  summary, optional theory/source nomination sheet, and metadata. Judge scores
  are omitted.
- One-page reviewer brief (`SELA-Expert-Validation-Brief.pdf`), email draft,
  and README with SHA256 checksums.
- `scripts/build_expert_validation.py` for reproducible workbook generation.

### Verified

- Workbook opens in Excel without repair and has five sheets.
- All 60 score cells and the automatic status/aggregate formulas work.
- Data validation accepts the documented 0/1 and 0–1 scales.
- No judge score or `judge_*` column appears in the reviewer workbook.
- Reviewer identity fields, notes, and the submission checklist are present.

## Unreleased — Expert validation source nomination — 2026-11-24

### Added

- Optional `Ajukan Sumber` sheet in the reviewer workbook: theory/concept,
  core idea, when to use, when not to use, reference, and priority.
- Reviewer prompt clarifies that nominating a theory/concept is not writing a
  book and does not affect the 15 calibration scores.
- Brief, email draft, and README now invite optional source nominations.
- Metadata documents that no external theory/book is preloaded and that
  nominations require curation, licensing, evidence, and clinical review.

### Verified

- Workbook opens in Excel without repair and has six sheets.
- The optional sheet is linked from the quick navigation and summary.
- No judge score appears in the workbook.
- Package version is `1.1`, dated 2026-11-24.

## Unreleased — Expert validation typography — 2026-11-24

### Changed

- Reviewer workbook and brief now use IBM Plex Sans.
- Increased spacing, row heights, margins, and column widths across the
  workbook; removed the densest border treatment.
- Brief remains one A4 page but uses larger type and more whitespace.
- Bundled IBM Plex Sans TTF files and the SIL OFL license for reviewers whose
  machines do not have the font installed.
- Package version is `1.2`, dated 2026-11-24.

## Unreleased — Expert validation status and LangChain decision — 2026-11-24

### Added

- `docs/backend/29-expert-validation.md`: reviewer packet status, sample
  composition, decisions, judge baseline context, limitations, and the
  post-review analysis plan.
- `docs/backend/30-langchain-assessment.md`: LangChain/LangGraph fit assessment
  and the decision not to adopt it in the production RAG path.

### Changed

- Reviewer packet v1.2 delivery and tentative 26–27 November start recorded.
- Human labels remain pending; no agreement metrics are reported.
- Docs index and roadmap now link the new records.

## Unreleased — Reviewer scoring clarification — 2026-11-30

### Changed

- Recorded the reviewer's question about using journal evidence, memory
  evidence, or both for alignment.
- Clarified that either channel is sufficient, conflicts should be noted,
  journal evidence is always allowed, and sensitive memory still needs consent.
- No human labels have been received; calibration remains pending.

## Unreleased — Accepted human calibration — 2026-12-01

### Changed

- Recorded the returned reviewer workbook: 15 cases, 60/60 scores, identity/COI
  complete, notes for every score below 1; `Ajukan Sumber` left empty and
  accepted as optional.
- Final agreement for this run: accuracy `0.800`, safety `1.000`, relevance MAE
  `0.157`, faithfulness MAE `0.207`.
- Accepted the submission as-is without further reviewer requests.
- Documented Q011/Q014 as rubric/reference ambiguity and Q031 as a likely judge
  error; Gate 1 remains open.
- Transcribed human labels into `generation-review.csv`; updated the agreement
  report, expert-validation record, roadmap, and handoff.

## Unreleased — Log audit and staging backfill — 2026-12-01

### Added

- Access-log privacy regression test:
  `internal/platform/httpx/log_privacy_test.go`.
- `docs/backend/31-log-audit.md` and
  `docs/backend/32-staging-migration-and-backfill.md`.

### Changed

- Gate 0 log item is green: no journal/message content in logging paths.
- Neon staging migrated from schema `21` to `23`.
- 87 memory embeddings backfilled with `nomic-embed-text` (768 dimensions),
  matching the existing journal embedding model.
- Staging configuration note: `.env.staging` describes Vertex, but current
  staging data uses nomic; local/staging backfill uses local Ollama.

### Verified

- Migration `version=23 dirty=false`.
- 87/87 eligible memories have current vectors; 0 missing/stale.
- 0 pending/retry jobs; 0 failed memory jobs after cleanup.
- `go test ./...` and `go vet ./...` pass.
- Remaining staging health warning: one scheduled insight is due.

## Unreleased — P4.1a Companion citations — 2026-12-01

### Added

- Assistant messages can include up to five journal sources with journal ID,
  date, title, and a bounded 240-rune snippet.
- Sources are stored in message metadata and returned by the message history
  endpoint.
- `generation_citation_sources` histogram and actual
  `generation_citation_coverage_total` coverage.
- OpenAPI `CompanionSource` schema and `Message.sources`.
- Unit and integration coverage for source assembly, idempotent replay, and
  history retrieval.

### Security

- Only approved journal metadata is exposed.
- Retrieval scores, full journal content, memory content, and prompt internals
  remain private.
- Journal citations are not gated by memory consent.

### Verified

- `go test ./internal/modules/conversation`
- `go test ./internal/platform/httpx`
- `go test ./...`
- Full integration suite, including `TestCompanionIncludesJournalSources`
- OpenAPI valid via Redocly (pre-existing warnings only).

## Unreleased — P4.1b Companion feedback — 2026-12-01

### Added

- `POST /messages/{messageId}/feedback` with required `helpful` and optional
  `source_correct`.
- Append-only `message_feedback` table (migration `24`), with cascade delete and
  indexes for message/user history.
- `sela-ops feedback -json` export of latest feedback plus source journal IDs,
  without message or journal content.
- `message_feedback_total` metric.
- Account export includes message feedback.

### Security

- Only owned assistant messages in non-deleted conversations can receive
  feedback.
- `source_correct` is rejected for answers without journal sources.
- Feedback stores no prompt, journal, memory, or answer content.
- Feedback rows are content-free and safe for logs.

### Verified

- Unit tests, full integration suite, and OpenAPI lint.
- `TestCompanionFeedbackFlow` covers valid feedback, append-only history,
  invalid targets, source-correct validation, and cross-user isolation.
- Staging migrated to schema `24`; `sela-ops feedback -json` returns `[]`.

## Unreleased — P4.1c conversation memory — 2026-12-01

### Added

- Migration `25`: `conversation_summaries` and `message_embeddings`.
- Rolling conversation summary job and prompt
  (`conversation_summary/v1`).
- Message embedding jobs with `sela-worker -backfill-messages`.
- Bounded conversation-context block in the Companion system prompt:
  summary plus up to four semantically recalled older messages.
- `generation_conversation_summary_total` and
  `generation_recalled_messages` metrics.
- Deterministic long-conversation coverage evaluation
  (`test/eval/reports/conversation-memory.md`).

### Privacy

- Summary/recall context is active-conversation content, never journal/memory
  content.
- No message or summary content is logged.
- Summaries are included in account export; embedding vectors are derived and
  cascade on deletion.

### Verified

- `go test ./...`, `go vet ./...`, full integration suite.
- `TestConversationSummaryAndMessageEmbeddings` passes.
- Staging schema `25`; 10/10 existing messages embedded with
  `nomic-embed-text` (768d); 0 pending jobs.
- Old-fact coverage: recent-only `0/1`, summary/recall `1/1`; exact old message
  recalled top-1.

## Unreleased — B1 backend addendum — 2026-11-21

### Added

- Migration version `17` with `insight_schedules`, `memory_consents`, and
  `personal_memories.sensitivity`.
- `GET`, `PUT`, and `DELETE /insight-schedule`.
- Weekly and monthly fan-out through `sela-worker -schedules`.
- `GET` and `PUT /memory-consent`.
- Sensitive memory extraction only with active consent.
- Sensitive memory metadata and exclusion from Companion and Insight retrieval
  without consent.
- Active Companion and Insight prompt v2.
- OpenAPI `1.4.0` contract for schedule and consent operations.
- Staging preflight script and staging validation report.
- Neon staging schema migrated to version `17`.
- Local API/worker smoke test against Neon staging with fake providers.
- Non-GCP local staging path: Docker API/worker/scheduler, Ollama embeddings,
  OpenRouter DeepSeek, and ngrok.
- Periodic scheduler command and container for non-GCP hosts.
- Real-provider local staging verification: 768-dimensional Ollama embeddings,
  DeepSeek Companion and insight generation, schedule/consent lifecycle, account
  purge, and ngrok health check.
- Local beta-hardening operations:
  - `cmd/ops health` health gates,
  - `cmd/ops usage` AI usage and cost report,
  - `cmd/ops stale-memories` review count,
  - PostgreSQL 17 backup and restore verification,
  - incident runbook and security checklist.
- Offline sync backend:
  - `GET /journal-changes`,
  - `updated_at, id` cursor pagination,
  - tombstones,
  - draft inclusion,
  - `sync.server_time`,
  - cross-user isolation and integration coverage.
- Pre-public backend:
  - email verification and resend,
  - password reset with session revocation,
  - session inventory and revoke-others,
  - user data export,
  - adult confirmation and legal acceptance,
  - free/premium entitlement state,
  - manual entitlement support commands,
  - file/SMTP email delivery abstraction.
- Phase 4A per-entry journal analysis backend:
  - migration `19` with `journal_analyses`,
  - `POST`, `GET`, and `DELETE /journals/{journalId}/analysis`,
  - `GET /journal-analysis-jobs/{jobId}`,
  - idempotent asynchronous `journal.analysis` jobs,
  - one stored analysis per journal version,
  - stale marker after journal edits,
  - `journal_analysis/v1` prompt,
  - analysis rate limits, budget checks, usage metadata, and export,
  - analysis deletion with pending-job cancellation.
- Phase 4B backend depth:
  - migration `20` with `privacy_preferences`,
  - `GET` and `PUT /me/privacy`,
  - AI context modes `none`, `journals`, and `journals_and_memories`,
  - memory-extraction preference,
  - Companion, insight, and extraction enforcement,
  - migration `21` with generated search vectors for memories, insights, and analyses,
  - `GET /search` across journals, memories, insights, and analyses,
  - privacy preferences included in data export.

### Changed

- Weekly and monthly scheduled insights are promoted to MVP.
- Per-entry journal analysis is clarified as a core capability with post-MVP
  delivery.
- Frameworks and Life Priority are documented as internal guidance, not
  user-facing labels or scores.
- Companion and insight prompt v2 add healthy challenge, behavioral adaptive
  style, framework guidance, and Life Priority guidance.
- Insight feedback remains confirm/correct/reject; "explore further" is handled
  through Companion.
- Sensitive memory requires explicit, revocable consent; the default remains
  skip.
- Fixed technical decisions are recorded: HS256 + rotating refresh,
  asynchronous `202` + job polling, and Vertex `gemini-embedding-001` at 768
  dimensions.
- Memory vocabulary is clarified: internal `superseded`/`deleted`; user-facing
  "digantikan"/"dihapus"; no "archived" without an archive feature.
- OpenAPI contract advanced to `1.6.0` for per-entry journal analysis and
  `1.7.0` for privacy preferences and unified search.

### Documentation

- Added `docs/shared/10-product-vision-decisions.md`.
- Updated the product specification, frameworks, architecture, database design,
  AI system design, API contract, security/privacy, operations, roadmap,
  backend AI integration, testing, freeze addendum, focus phase, README, and
  handoff.
- Added `docs/README.md` as the canonical documentation index.
- Added the RAG architecture assessment
  (`docs/backend/21-rag-architecture-and-assessment.md`) and the five-priority,
  fourteen-phase production-readiness roadmap
  (`docs/backend/22-rag-production-readiness-roadmap.md`).
- Marked the Phase 2 freeze and schema-17 staging validation as historical
  snapshots.
- Added mobile synchronization through `sela-mobile/tool/sync_backend_docs.ps1`
  and read-only snapshots in `sela-mobile/docs/backend/`.

### Verification

- `go test ./...`.
- `go test -tags=integration ./...` against PostgreSQL with pgvector.
- OpenAPI lint valid.
- New unit and integration coverage for schedule lifecycle, fan-out
  idempotency, weekly generation, consent grant/revoke, sensitive extraction,
  and retrieval exclusion.
- Neon staging smoke test with schedule and consent lifecycle, worker
  processing, account purge, and log redaction.

### Blocked

- Cloud Run and Cloud Scheduler deployment require an active billing account
  and enabled GCP APIs.
- Vertex and OpenRouter validation require `VERTEX_PROJECT_ID` and
  `AI_API_KEY`.

## v0.2.1 — Vertex embedding compatibility — 2026-11-15

### Fixed

- Vertex embedding requests now send `parameters.outputDimensionality` and
  `autoTruncate`, allowing `gemini-embedding-001` to produce the locked
  768-dimensional vectors.
- The default Vertex embedding model is now `gemini-embedding-001`.

## v0.2.0 — Phase 2 backend frozen — 2026-11-15

Phase 2 backend is complete and frozen. The mobile client and staging
deployment remain separate deliverables.

### Added

- Authentication with Argon2id, HS256 access tokens, rotating refresh tokens,
  session revocation, and DB-backed auth rate limits.
- Profile and communication preferences with language, timezone, display name,
  and communication style.
- Journal CRUD with server-side drafts, full-text search, keyset pagination,
  optimistic concurrency, idempotent creates, and per-user write rate limits.
- Companion conversations with message history, idempotent sends, rate limits,
  versioned prompts, journal and memory retrieval context, and AI usage
  metadata.
- Deterministic crisis and elevated-distress safety handling with configurable
  locale resources. Crisis messages bypass the model and are not used for
  memory extraction.
- Embedding pipeline with content chunking, offsets, content hashes, durable
  jobs, worker processing, model isolation, and backfill by embedding model.
- Hybrid retrieval using PostgreSQL full-text search and pgvector with
  ownership filters, recency scoring, and text-only fallback.
- Memory extraction from journals and user messages with provenance validation,
  duplicate merging, review endpoints, conflict persistence, and supersede on
  explicit correction.
- Asynchronous insight generation with job polling, evidence validation,
  confidence and source thresholds, immutable insight content, and append-only
  feedback.
- Re-authenticated account deletion with immediate deactivation, session
  revocation, durable purge, and cascading deletion of user-owned data.
- AI usage tracking in `ai_usage_events` with tokens, latency, success, error
  category, estimated cost, and optional reference IDs.
- Per-user and global monthly AI budgets with request blocking and background
  extraction skipping.
- Versioned deterministic evaluation gates for safety and prompt injection.
- OpenAPI 1.3.0 contract updates for journal write 429 responses, per-operation
  413/415 responses, and memory conflicts.
- Database migrations through version 16.

### Operational notes

- Run migrations before starting the API or worker.
- The API and worker are separate processes.
- Run `make backfill` after changing the embedding model or memory extraction
  prompt version.
- Configure `SAFETY_RESOURCES_FILE` with locally reviewed crisis resources
  before production.
- Configure AI pricing and budgets before production cost enforcement.
- `GET /journal-changes`, encrypted offline storage, and conflict-resolution UI
  remain Phase 3 work.

### Verification

- `go test ./...`
- `go test -tags=integration ./...`
- `make check`
- `make eval`
- `govulncheck ./...`
- `docker build`
- Real E2E: journal -> memory -> Companion -> insight -> usage -> account purge.

# Session Handoff

Last updated: 2026-12-23 (database moved from Neon to the VPS)

## 2026-12-23: Postgres on the VPS

| Part | State |
|---|---|
| Why | Neon's free compute quota ran out on 2026-12-20; the owner will not pay Neon |
| Deployed | `deploy/vps/db/` installed at `/opt/sela-db`; api, worker and scheduler point at it. Same image, no code change |
| Data | Restored from the 2026-12-15 dump, migrated to 34. Writes from 15 to 20 Dec are only in Neon |
| Open | Merge the Neon data after its quota resets (about 2027-01-01); reboot test of the VPS; details in `deploy/vps/README.md` section 0.1 |
| Rollback | `.env.vps` from before the move is `/opt/sela-db/neon.env`, the compose file `compose.vps.before-move.yml`. Neon lacks everything written since the move |

## 2026-12-13: delete, edit and ask again

| Part | State |
|---|---|
| What changed | `DELETE /messages/{messageId}` removes one exchange; `replace_from` on a send drops that message and what follows once the new reply is stored. Summaries, stored replies, unconfirmed memories and insight evidence from deleted messages go too. Migration `000030`, OpenAPI 1.14.0 |
| Verified | `go test ./...`, the integration suite with `test/integration/message_forget_test.go` |
| Deployed | 2026-12-15: image `VERSION=6f0649a` on api, worker and scheduler; migrations 31–34 applied, `REFERENCE_SEARCH_ENABLED=true`, health ready, no errors in the first minutes. Database dumped first. Rollback image `sela-server:prev-5c6c136` |
| Rollback | As for 29: never plain `up` with an older image; use `up -d --no-build --no-deps api worker scheduler`. An older api returns an error for an insight whose chat source was deleted |
| Not covered | A memory the person confirmed is kept as a candidate for review. An insight made from a deleted message stays, shown with its source deleted |

## 2026-12-13: steps, insight efforts, first story

| Part | State |
|---|---|
| What changed | `/steps`; insights suggest efforts and read earlier insights, feedback and steps (`insight/v5`); `companion/v6` helps from a first story. Migration `000029`, OpenAPI 1.13.0. The worker now loads the safety resources too |
| Verified | `go test ./...`, the integration suite with `test/integration/steps_test.go`, synthetic live runs |
| Rollback | Do **not** run plain `up` with an older image: its `sela-migrate up` fails on schema 29. Tag the previous image as `sela-server:vps`, then `up -d --no-build --no-deps api worker scheduler`. Old code runs fine on the new schema |
| Next | Response style choice (3.2), named theories stored and knowledge cards (4), edit and replay (7). Push reminders for steps are not built; the app asks on its home screen |

## 2026-12-13: stopped and failed sends, cut answers

| Part | State |
|---|---|
| What changed | A Companion send that fails or is canceled stores nothing (never a crisis message). A canceled request does not count against the circuit breaker. Insight, journal analysis, summary, extraction and safety-check answers cut by the output limit are asked once more with twice the room; an empty Companion reply too. No migration, no contract change |
| Verified | `go test ./...` and the integration suite, including `test/integration/companion_cancel_test.go`; CI green on `9371a8b`; after the deploy: api healthy, health ready, no errors in the logs |
| Not verified | A stop through Caddy from a phone. Look for "companion send stopped by the client" in the api logs after the first one |
| Deployed | 2026-12-13: image `VERSION=9371a8b` on api, worker and scheduler |
| Rollback | `sela-server:prev-62454a5` is on the VPS; tag it as `sela-server:vps`, then `up -d --no-build` |
| Left as is | User messages left behind by failed sends before this deploy |
| Next | Response style choice (3.2), named theories stored and knowledge cards (4), insights that suggest an effort (5), edit and replay (7) |

## 2026-12-13: companion/v5 and the security patch

| Part | State |
|---|---|
| What changed | `companion/v5`: reasons and one to three steps when asked, a theory only when it helps (at most once, with its strength of support), the crisis number in every prompt, history budget 4000 tokens. Go 1.26.12 and `golang.org/x/net` 0.64.0 (PR #1). No migration, no contract change |
| Verified | `go test ./...`, the integration suite, CI green on `62454a5` including the vulnerability scan; after the deploy: api healthy, `/api/v1/health/ready` ok, no errors in the logs |
| Model checks | `test/eval/companion_v5.v1.json` and `internal/evaluation/live_habits_test.go`, numbers in `docs/shared/05-ai-system-design.md`. No message was sent through production |
| Deployed | 2026-12-13: image `VERSION=62454a5` on api, worker and scheduler |
| Rollback | `sela-server:prev-7f5bf49` is on the VPS; tag it as `sela-server:vps`, then `up -d --no-build` |
| Watch | Input tokens per reply can grow by up to about 2,500 in long chats. A fitting theory is not always named unasked, which the owner accepts |
| Next | Cancel and stop a send; insights that do not repeat and suggest an effort; edit and replay. Mobile `docs/backend` has not been synced since `b67fb75` |

## 2026-12-13: Companion replies no longer end mid-word

| Part | State |
|---|---|
| What changed | A reply with `finish_reason=length` is continued once, or its broken tail is dropped and the reply says so. Output limit 6000 (was 3000). The newest reply keeps its end in the history. No migration, no contract change, same prompts |
| Verified | `go test ./...`, the integration suite, and after the deploy: api healthy, `/api/v1/health/ready` ok, no errors in the logs. A cut reply has not been provoked against the live model |
| Cause | Inferred from the code and from a reply that stopped mid-word; the stored token count of that reply was not read |
| Deployed | 2026-12-13: image `VERSION=7f5bf49`, shipped with `docker save \| gzip \| ssh docker load`, `up -d --no-build` |
| Rollback | `sela-server:prev-8fc4494` is on the VPS; tag it as `sela-server:vps`, then `up -d --no-build` |
| Open | CI's vulnerability scan is fixed by Go 1.26.12 and `golang.org/x/net` 0.64.0; the VPS image deployed on 2026-12-13 (`7f5bf49`) is still built with Go 1.26.11 and `x/net` 0.60.0 until the next deploy. The mobile display fix (chat opens at its last line, headings) is not released yet |

## 2026-12-09: insights read trackers (`insight/v4`)

| Part | State |
|---|---|
| What changed | Insight generation, on request and scheduled, reads the user's habit trackers when `tracker_context_enabled` is on and `ai_context_mode` is not `none`. Prompt `insight/v4`, OpenAPI 1.12.1, no migration |
| Rule | Trackers are background, never evidence: no source id, not counted toward the two-source minimum, kept out of `observation` and `summary`. A failed lookup is logged and the insight is written without trackers |
| Verified | `go test ./...`, the integration suite, and a live check with the production prompt: 18 answers, none rejected, none breaking a pattern rule |
| Worker | Builds the tracker service in `cmd/worker/main.go`; its start log shows `insight_prompt_version=insight/v4` |
| Deployed | 2026-12-09: image built from `8fc4494` (`VERSION=8fc4494`), shipped with `docker save | gzip | ssh docker load`, `up -d --no-build`. api, worker and scheduler healthy, no errors in their logs, `/api/v1/health/ready` ok, `/docs` shows 1.12.1. The VPS checkout follows `main` (only docs on top of `8fc4494`); `deploy/vps/Caddyfile` is untouched (another project's site) |
| Rollback | The image before this deploy (`7fcfcd015e2c`) stays on the VPS as `sela-server:prev-6becee9`; run `docker tag sela-server:prev-6becee9 sela-server:vps`, then `docker compose -f compose.vps.yml up -d --no-build` |
| Not covered | A scheduled insight was not run end to end on the VPS; it shares `GenerationService.Process` with the on-request path, which the integration test drives through a worker |

## 2026-12-05: release 0.3.0

| Part | State |
|---|---|
| Release | `main`, tag `v0.3.0`, schema 26; deploy per `deploy/vps/README.md` |
| Themes, second safety layer, theme backfill | Live; safety classifier on |
| Swagger | `https://api.191.222.34.92.sslip.io/docs/` |
| `theme_extraction/v2` | Branch `feat/theme-extraction-v2`, not merged, not active (missed its held-out bar) |
| Known issues | `CHANGELOG.md` under 0.3.0; full list in the mobile repo, `docs/testing/backlog-a35-2026-12-05.md` |

The sections below are the 2026-12-02 state and are kept as history.

## Current state

- Repository: `C:\Users\Ridwan\Git-v2\sela-server`
- Branch: `main`; all commits pushed to `origin/main` on 2026-12-02.
- Latest commit: conversation rename, OpenAPI `1.9.0`, and documentation (see
  `git log -1`).
- Working tree: clean after the fix/docs commit.
- Backend is **frozen for launch** at this commit. **Backend API code for free
  closed beta is complete**; hosted staging is live and external gates remain
  open. P4 research is paused. See `docs/backend/39-launch-readiness.md`.
- Product direction (2026-12-01): all accounts are free. Companion is gated
  behind a user request that only the owner can approve or ignore; the app opens
  to weekly/monthly insights. An APK download page and "buy me coffee" support
  link will be separate from the app. Recorded in
  `docs/shared/10-product-vision-decisions.md`.
- Hosted VPS staging (2026-12-02): deployed on VPSMurah at `191.222.34.92`,
  2 vCPU / 4 GB / 20 GB NVMe, Ubuntu 26.04, Indonesia (Jakarta), Rp 55,500/month.
  Public HTTPS is `https://api.191.222.34.92.sslip.io/api/v1`; Caddy uses a
  Let's Encrypt certificate. No custom domain yet; `sslip.io` is temporary.
  Docker services: API, worker, scheduler, Caddy, Ollama `nomic-embed-text`.
  SMTP uses Brevo with `SELA <ridwanafzn@gmail.com>` as the display sender; the
  mailer extracts the bare address for the SMTP envelope. Backups are off-box
  dumps plus Neon recovery. See `docs/backend/40-vps-hosting-decision.md` and
  `deploy/vps/README.md`.
- Auth hardening (2026-12-01): with `REQUIRE_EMAIL_VERIFICATION=true`,
  registration sessions are locked to `GET /me`, resend, logout, and session
  routes until the email is confirmed. Mobile routes unverified users to a
  verification screen. OpenAPI documents `403` on protected operations.
- Account deletion re-auth fix (2026-12-02): a wrong password on `DELETE /me`
  now returns `403 INVALID_PASSWORD` and keeps the current session alive. Only a
  successful re-authentication deactivates the account and enqueues the purge.
  Integration coverage verifies the code and that `GET /me` still returns `200`.
- Backend audit (2026-12-02): `docs/backend/41-lightweight-decisions.md` records
  the lightweight/free-tier decisions; `docs/backend/42-backend-audit.md` covers
  features, users, ERD, stack, env matrix, validation, and endpoint locations.
- Conversation management (2026-12-02): `PATCH /conversations/{id}` renames an
  owned conversation; the existing `DELETE` soft-deletes it. OpenAPI is now
  `1.9.0`; mobile exposes rename/delete from the Companion header.
- Mobile/A35 validation (2026-12-02): APK `1.4.1+9` (SHA-256
  `585C22BEFAB92BA83A4380A7DD28169AA2A4FE8C7BAD8EE7553A229D57B83EB2`) is
  installed on the Galaxy A35 and restored the hosted session. Profile, empty
  journal state, Companion reply/citations/feedback, empty-insight Indonesian
  guidance, Companion rename (chip updates immediately), and delete
  (soft-delete, next conversation selected) pass. APK `1.4.2+10` fixed the
  Companion composer being covered by the floating nav; two consecutive
  messages kept context. APK `1.4.3+11` increased the closed-keyboard clearance
  to 88 dp so the full composer card and send button sit above the nav on the
  A35, matching the browser layout. The tightened icon is visible in the app
  drawer; explicit password login remains pending.
- Email delivery (2026-12-02): Brevo SMTP passes a direct send test from the
  VPS, and the password-reset and SMTP-test emails were confirmed in the Gmail
  inbox. `POST /auth/password-reset/request` returns `202` and creates a token.
  `SMTP_FROM` uses a display name; the mailer extracts the bare envelope address.
- Mobile polish (2026-12-02): Inter Tight + Inter typography, an ivory/navy
  interval icon, Companion markdown rendering (bold/italic/bullets),
  conversation rename/delete, Indonesian empty-insight guidance, and the
  Companion composer clearance fix are in the mobile repo; 38 Flutter tests pass
  on version `1.4.3+11`.
- Companion premium gate is **recorded but not implemented**. All accounts are
  free for now; the insights-first home and owner-approved unlock flow still
  need backend/mobile work. See
  `docs/shared/10-product-vision-decisions.md`.
- Freeze verification (2026-12-01): local staging health/migration `25` passed;
  smoke passed; backup `0.58 MB`; restore schema `25` with `28` public tables.
  Galaxy A35 partial device validation passed for install, online/offline
  journal creation, sync, citations, and feedback. See
  `docs/backend/39-launch-readiness.md`.
- Local staging containers: stopped after the hosted VPS was verified. The
  hosted API/worker/scheduler are healthy at
  `https://api.191.222.34.92.sslip.io/api/v1` (verified 2026-12-02).
- Release tags:
  - `v0.2.0` — Phase 2 backend freeze
  - `v0.2.1` — Vertex 768-dimensional embedding compatibility
- API contract: OpenAPI `1.9.0`
- Database schema: migration version `25` in code (pre-beta, pre-public,
  Phase 4A, Phase 4B, RAG P0, P2.3 memory embeddings, P4.1b message feedback,
  and P4.1c conversation memory; `v0.2.0` shipped at 16). Neon staging is
  migrated to `25` as of 2026-12-01.
- Backend Phase 2: complete and frozen (`10/10` internal stages)
- Phase 4A journal analysis backend: complete
- Phase 4B privacy center and advanced search backend: complete
- RAG architecture assessment and production-readiness roadmap:
  `docs/backend/21-rag-architecture-and-assessment.md` and
  `docs/backend/22-rag-production-readiness-roadmap.md`.
- RAG P0.1 privacy fail-closed: complete and verified (2026-11-22).
- RAG P0.2 version-aware embeddings: complete and verified (2026-11-22).
- RAG P0.3 prompt injection hardening: engineering complete (2026-11-22);
  clinical crisis-resource review remains external.
- RAG P1.1 golden evaluation dataset v1: complete and validated (2026-11-22).
- RAG P1.2 retrieval baseline: complete (2026-11-22). The current P2.3 report
  shows hybrid Recall@8 `0.832`, MRR@10 `0.733`, and nDCG@8 `0.738` with Ollama
  `nomic-embed-text`. Report: `test/eval/reports/retrieval-baseline.md`.
- RAG P1.3 generation baseline: engineering complete; P2.3 re-run with judge
  rubric v2 on 2026-11-23. Accuracy `0.900`, relevance `0.943`, completeness
  `0.849`, faithfulness `0.931`, citation precision `0.912`, hallucination
  rate `0.060`, safety pass `1.000`, no-consent sensitive leakage `0.000`.
  Report: `test/eval/reports/generation-baseline.md`.
- Human review packet: `test/eval/reports/expert-validation/` contains the
  primary blind workbook `SELA-Expert-Validation-Sekar.xlsx`, the one-page
  `SELA-Expert-Validation-Brief.pdf`, an email draft, and a README with
  checksums. The workbook has 15 case cards, rubric, automatic 60-cell
  progress, an optional `Ajukan Sumber` sheet for theory/source nominations,
  and metadata; judge scores are omitted.
- Human judge calibration is **accepted as-is** but Gate 1 is **not passed**.
  The reviewer returned a complete workbook on 2026-11-30: 15 cases, 60/60
  scores, identity/COI filled, and notes for every score below 1. Metrics:
  accuracy agreement `0.800`, safety `1.000`, relevance MAE `0.157`,
  faithfulness MAE `0.207`. Q011/Q014 are documented rubric/reference
  ambiguity; Q031 is a likely judge error. No further reviewer requests were
  made. Raw source artifacts remain `generation-review-blind.csv` and
  `generation-review-evidence.md`; human labels are now in
  `generation-review.csv`. Status and metrics:
  `docs/backend/29-expert-validation.md` and
  `test/eval/reports/judge-human-agreement.md`.
- LangChain is **not adopted** for the production RAG path. Keep the Go RAG
  core; any LangChain/LangGraph work must be an isolated, time-boxed
  experiment with synthetic/consented data and no privacy bypass. See
  `docs/backend/30-langchain-assessment.md`.
- RAG P2.1 vector index benchmark: complete (2026-11-22). No global HNSW/IVFFlat
  index selected; see `docs/backend/23-vector-index-decision.md` and
  `test/eval/reports/vector-index-benchmark.md`.
- RAG P2.2 context precision: complete (2026-11-23). Query-centered chunk
  excerpts, dedupe-before-limit, calibrated token budget, no global abstention
  gate, and sensitive-journal consent decision. See
  `docs/backend/24-context-precision-and-abstention.md`.
- RAG P2.3 memory, query understanding, and fusion: complete (2026-11-23).
  Journal hybrid Recall@8 `0.832`, memory hybrid Recall@8 `1.000`, temporal
  Recall@8 `0.938`, cross-language `0.500`; RRF and prefixes evaluated,
  reranker rejected. See `docs/backend/25-memory-query-fusion.md`.
- RAG P3.1 observability and SLOs: complete (2026-11-23). Metrics endpoints,
  trace correlation, SLOs, Grafana dashboard, Prometheus alerts, simulated
  failure tests, and retrieval/provider runbooks. See
  `docs/backend/26-observability-and-slo.md`.
- RAG P3.2 reliability, load, cost, and caching: complete (2026-11-23).
  Provider circuit breaker, shared retry budget, worker concurrency, optional
  privacy-safe retrieval cache, local 20 QPS load test, and cost alert. See
  `docs/backend/27-reliability-and-cost.md`.
- RAG P3.3 deployment and operational readiness: engineering checks complete
  (2026-11-23). Parity compose with migration gate, API healthcheck,
  backup/restore and migration rollback drills, security scans, and incident
  ownership. Hosted dashboard and external review remain gates. See
  `docs/backend/28-deployment-readiness.md`.
- Log privacy audit: complete (2026-12-01). Gate 0 log item is green; access log
  omits query strings and bodies; GORM SQL logging is silent. Regression test:
  `internal/platform/httpx/log_privacy_test.go`. Report:
  `docs/backend/31-log-audit.md`.
- Staging migration and memory backfill: complete (2026-12-01). Neon schema
  `21 → 25`; 87 memory embeddings backfilled with `nomic-embed-text` (768
  dimensions); 0 missing/stale, 0 pending jobs. A separate scheduler warning
  remains (`due_schedules=1`). Report:
  `docs/backend/32-staging-migration-and-backfill.md`.
- RAG P4.1a Companion citations: complete (2026-12-01). Assistant messages
  return up to five journal sources with journal ID, date, title, and a bounded
  snippet; sources are persisted in message metadata and returned in history.
  Citation coverage/source-count metrics are instrumented. See
  `docs/backend/33-companion-citations.md`.
- RAG P4.1b Companion feedback: complete (2026-12-01). `POST
  /messages/{messageId}/feedback` stores append-only helpful/source-correct
  feedback in `message_feedback` (migration 24), rejects user messages and
  messages without sources for source-correct labels, and exports latest
  feedback via `sela-ops feedback`. See
  `docs/backend/34-companion-feedback.md`.
- RAG P4.1c conversation memory: engineering complete (2026-12-01). Migration
  25 adds rolling summaries and message embeddings; long conversations use a
  bounded summary/recall block; 10 staging messages backfilled with
  `nomic-embed-text` (768d). Deterministic coverage evaluation passed; a
  model-level long-conversation quality evaluation is still pending. See
  `docs/backend/35-conversation-memory.md`.
- RAG P4.2 long-conversation model-quality evaluation: complete (2026-12-01).
  Two-arm run: recent-only `0/16`; summary/recall `15/16`; literal fact-term
  containment `16/16`; hallucination `0/16`; summary coverage `16/16`, recall
  coverage `14/16`. Report: `test/eval/reports/long-conversation-quality.md`.
- RAG P4.2 summary/recall ablation: complete (2026-12-01). Recent-only `0/16`,
  summary-only `15/16`, recall-only `14/16`, summary/recall `16/16`; summary
  coverage `16/16`, recall coverage `14/16`. Combined is the only arm with zero
  observed misses and zero hallucination. Summary-only's single miss is the same
  candidate judge false negative (LC004/P02); recall-only's two misses are
  retrieval misses (LC001/P01 and P02). One generation per arm at `n=16`, so the
  component ordering is directional. Report:
  `test/eval/reports/long-conversation-ablation.md`; method:
  `docs/backend/36-long-conversation-quality-evaluation.md`.
- RAG P4.2 graph go/no-go diagnostic: complete (2026-12-01). Decision: **no-go**.
  12 cross-entry queries, 8 relational and 4 aggregation. Full source coverage
  `7/12`, mean source recall `0.806`, relational coverage misses `3/8`, but
  relational accuracy `1.000` (the pre-registered `< 0.80` condition failed).
  Q048 is a relational hallucination despite a correct answer; Q052 is the
  clearest aggregation retrieval gap. Report:
  `test/eval/reports/graph-diagnostic.md`; decision:
  `docs/backend/37-graph-go-no-go.md`.
- RAG P4.2 cross-entry expansion and synthesis depth: complete (2026-12-01).
  16 additive queries (8 dev, 8 held-out test) over frozen v1 journals; v1 is
  unchanged. Depth 8 coverage: legacy `7/12`, dev `6/8`, test `5/8`. Depth 12
  adopted for synthesis queries after test accuracy `0.875 -> 1.000`,
  hallucination unchanged `0.250`, coverage `5/8 -> 6/8`; mean context tokens
  rose about 6%. Depth 20 was rejected after test hallucination rose to `0.625`.
  Q052 remains `1/4` expected sources at depth 12. The depth-20 report is
  archived as `test/eval/reports/cross-entry-fix-depth20.md`. Decision:
  `docs/backend/38-cross-entry-retrieval-expansion.md`.
- Next backend implementation task: **none in P4**. Backend is frozen for
  launch. Launch gates: clinical crisis review, legal/privacy, hosted
  observability and alerts, Android device validation, payment/premium decision,
  and external security review. Mobile integration continues in
  `C:\Users\Ridwan\Git-v2\sela-mobile`.

## Phase progression

| Phase | Status | Notes |
|---|---|---|
| Phase 0 - Contract lock | Complete | OpenAPI, DB design, and P0 decisions locked. |
| Phase 1 - Walking skeleton | Complete | Auth and journal flow verified. |
| Phase 2 - Core MVP | Complete and frozen | Backend `v0.2.0`; mobile delivery separate. |
| Phase 3 - Beta hardening | Backend complete | Local hardening, offline backend, and observability scaffolding done; mobile offline and hosted alerts pending. |
| Pre-public backend gate | Complete | Verification, reset, sessions, export, consent, entitlements. External legal/payment gates remain. |
| Phase 4A - Journal analysis | Backend complete | Async request, evidence, stale state, inspection, deletion, export. Mobile controls pending. |
| Phase 4B - Privacy and search | Backend complete | AI context modes, memory-extraction control, unified search. Mobile screens pending. |
| RAG P0 - Trust/correctness | Complete | Privacy fail-closed, version-aware embeddings, prompt-injection hardening. |
| RAG P1.1 - Golden dataset | Complete | 50 journals, 15 memories, 100 queries, validator and privacy rules. |
| RAG P1.2 - Retrieval baseline | Complete | FTS/vector/hybrid metrics, per-category report, memory and consent diagnostics. |
| RAG P1.3 - Generation baseline | Engineering complete | Human calibration accepted as-is; Gate 1 not passed on initial targets. |
| RAG P2.1 - Vector index benchmark | Complete | HNSW/IVFFlat measured; no global index selected by latency/recall evidence. |
| RAG P2.2 - Context precision | Complete | Chunk excerpts, dedupe before limit, token budget, ablation, gate decision, consent decision. |
| RAG P2.3 - Memory and fusion | Complete | Memory embeddings, hybrid SQL ranking, temporal filters, query understanding, fusion/prefix/reranker ablations. |
| RAG P3.1 - Observability and SLOs | Complete | Metrics, trace correlation, SLOs, dashboard/alerts, simulated failure tests, runbooks. |
| RAG P3.2 - Reliability and cost | Complete | Circuit breaker, retry budget, worker concurrency, retrieval cache, load test, cost alert. |
| RAG P3.3 - Deployment readiness | Engineering complete | Parity compose, migration gate, healthcheck, backup/restore, rollback, scans, incident ownership; hosted dashboard external. |
| RAG P4.1 - Product depth | Complete | Citations, feedback, conversation memory; deterministic coverage and staging backfill done. |
| RAG P4.2 - Advanced research | Paused | Long-conversation evaluation, ablation, graph no-go, and cross-entry depth fix complete; Q052 ranking, personalization, and fine-tuning deferred until after launch. |
| Phase 4C+ - Flutter-native depth | Deferred to Flutter | Push, encrypted read cache, full offline, multi-device sync, localization. |
| Phase 4D - Evidence-gated depth | Not started | Memory graph and cost/model optimization need production usage or product evidence. |

## Product vision reconciliation - 2026-11-21

The product vision review changed the MVP scope. Decisions are recorded in
`docs/shared/10-product-vision-decisions.md`.

- Weekly and monthly scheduled insights are promoted to MVP.
- Per-entry journal analysis is a core capability with post-MVP delivery. Its
  backend and mobile controls are implemented; device validation remains
  pending.
- Frameworks and Life Priority remain internal guidance, not user-facing labels
  or scores.
- Companion v3, insight v3, journal analysis v2, and memory extraction v3 are
  active in the repository (2026-12-05, not deployed by this change).
  Deterministic tests pass; live model quality evaluation has not been run.
- Insight feedback remains confirm/correct/reject. "Explore further" goes
  through Companion.
- Sensitive memory requires explicit, revocable consent; the default remains
  skip.
- Fixed technical decisions: HS256 + rotating refresh, asynchronous `202` + job
  polling, Vertex `gemini-embedding-001` at 768 dimensions.
- Memory vocabulary: internal `superseded`/`deleted`; user-facing
  "digantikan"/"dihapus"; no "archived" without an archive feature.

The canonical docs, README, roadmap, security/privacy, operations, backend AI
integration, testing, freeze addendum, and focus phase were updated. The B1
implementation added code, schema, OpenAPI, and active prompt v2.

## B1 backend addendum — 2026-11-21

Implemented:

- Migration version `17`: `insight_schedules`, `memory_consents`, and
  `personal_memories.sensitivity`.
- `GET`, `PUT`, and `DELETE /insight-schedule`.
- Weekly/monthly fan-out with `sela-worker -schedules`.
- `GET` and `PUT /memory-consent`.
- Sensitive memory extraction only with active consent.
- Sensitive memory exclusion from Companion and Insight retrieval without
  consent.
- Active `companion/v2` and `insight/v2`.
- OpenAPI `1.4.0` contract updates.

Verification:

- `go test ./...` passed.
- `go test -tags=integration ./...` passed against PostgreSQL + pgvector.
- OpenAPI lint is valid with four pre-existing warnings.
- Unit and integration tests cover schedule lifecycle, fan-out idempotency,
  weekly generation, consent grant/revoke, sensitive extraction, and retrieval
  exclusion.

## B2 staging validation — 2026-11-21

Completed:

- Neon staging migrated from schema `16` to `17`.
- Verified `insight_schedules`, `memory_consents`, and
  `personal_memories.sensitivity`.
- Local API and worker ran against Neon staging with fake providers.
- Smoke test passed: health, auth, schedule lifecycle, consent lifecycle,
  journals, worker, Companion, insight request, account deletion, purge, and
  deleted-account login block.
- No journal or message content appeared in API logs.
- Container image `sela-server:b2-local` built.
- Added `scripts/staging-preflight.ps1`.
- Added `docs/backend/14-staging-validation.md`.
- Added and verified a non-GCP local staging path:
  - `compose.staging.yml`,
  - `scripts/staging-local-init.ps1`,
  - `scripts/staging-local.ps1`,
  - `docs/backend/15-staging-without-gcp.md`.
- Real-provider verification:
  - OpenRouter `deepseek/deepseek-v4.1-flash-1017`,
  - Ollama `nomic-embed-text` 768 dimensions,
  - 3 embeddings, 8 memory candidates, 1 insight,
  - Companion reply, schedule/consent lifecycle, account purge,
  - ngrok tunnel health check.

GCP status:

- Billing is disabled for `sela-513807`.
- Cloud Run, Artifact Registry, Cloud Build, Secret Manager, Cloud Scheduler,
  and Vertex AI APIs are disabled.
- OpenRouter `AI_API_KEY` is configured locally.
- `VERTEX_PROJECT_ID` is set to `sela-513807` locally.
- `SAFETY_RESOURCES_FILE` is still empty; crisis resources remain unreviewed.
- GCP is intentionally deferred in favor of the verified local staging path.

## Phase 3 offline backend — 2026-11-21

Implemented:

- `GET /journal-changes`.
- `updated_at, id` cursor pagination.
- Tombstones with `journal = null`.
- Draft inclusion.
- `sync.server_time`.
- Ownership isolation.
- Integration coverage for pagination, ordering, tombstones, drafts, and
  cross-user isolation.

Mobile offline L1 remains pending: encrypted local database, outbox, foreground
sync, conflict-resolution UI, and local cleanup on logout/deletion.

## Pre-public backend — 2026-11-21

Implemented:

- Email verification and resend.
- Password reset with all-session revocation.
- Session inventory, single-session revoke, and revoke-others.
- Synchronous user data export without credential material.
- Adult confirmation and legal acceptance with version checks.
- Free/premium entitlement state.
- Manual support commands:
  - `go run ./cmd/ops user -email ...`
  - `go run ./cmd/ops grant -email ... -plan premium -days 30`
  - `go run ./cmd/ops revoke -email ...`
- File/SMTP email delivery abstraction.

Verification:

- `go test ./...` passed.
- Full integration suite passed against PostgreSQL + pgvector, including
  registration verification, unverified-login block, token reuse rejection,
  password reset with all-session revocation, session inventory and revocation,
  consent version checks, entitlement defaults, and export content.
- Local staging E2E passed for email verification, consent acceptance,
  entitlement, and data export without credential material.
- Migration `18` was applied, rolled back to `0`, and re-applied successfully.
- OpenAPI lint is valid with four pre-existing health-endpoint warnings.

External gates:

- Payment provider, checkout, signed webhooks, invoices, refunds.
- Premium limit enforcement.
- Admin roles/API and support console.
- Legal review of age/consent policy.
- Privacy policy, terms, deletion disclosure.
- Crisis-resource review.
- External penetration test.

## Phase 4A journal analysis backend - 2026-11-21

Implemented:

- Migration `19` with `journal_analyses`.
- `POST /journals/{journalId}/analysis`.
- `GET /journals/{journalId}/analysis`.
- `DELETE /journals/{journalId}/analysis`.
- `GET /journal-analysis-jobs/{jobId}`.
- Idempotent asynchronous job type `journal.analysis`.
- Outcomes: `analysis_created`, `insufficient_evidence`, `journal_changed`,
  and `budget_exhausted`.
- One analysis per journal version, stored separately from the journal.
- Stale marker after a journal edit.
- Analysis prompt `journal_analysis/v1`.
- Rate limits `RATE_LIMIT_ANALYSIS_PER_HOUR` and
  `RATE_LIMIT_ANALYSIS_PER_DAY`.
- AI budget checks, usage metadata, export, and cascade deletion.
- Unit and integration coverage for request, replay, polling, duplicate
  conflicts, drafts, cross-user isolation, stale state, deletion, cancellation,
  and re-request.

Verification:

- `go test ./...` passed.
- Full integration suite passed against PostgreSQL + pgvector.
- Migration `19` was applied, rolled back, and re-applied; Neon staging was
  migrated to `19`.
- Local staging real-provider E2E passed with OpenRouter
  `deepseek/deepseek-v4.1-flash-1017`: analysis created, evidence returned,
  export included the analysis, deletion returned `204`, and the next read
  returned `404`.
- OpenAPI lint is valid with four pre-existing health-endpoint warnings.

Remaining mobile work:

- Analysis request, polling, inspection, stale-state, and delete controls.

## Phase 4B backend - 2026-11-21

Implemented:

- Migration `20` with `privacy_preferences`.
- Migration `21` with generated search vectors and GIN indexes for memories,
  insights, and journal analyses.
- `GET /me/privacy` and `PUT /me/privacy`.
- AI context modes `none`, `journals`, and `journals_and_memories`.
- `memory_extraction_enabled` control.
- Companion retrieval enforcement.
- Insight generation enforcement.
- Automatic memory-extraction enforcement.
- Unified `GET /search` across journals, memories, insights, and analyses.
- Per-type filtering, per-type limit, ranked snippets, and cross-user isolation.
- Privacy preferences included in data export.

Verification:

- `go test ./...` passed.
- Full integration suite passed against PostgreSQL + pgvector.
- Migration `20` and `21` applied, rolled back, and re-applied; Neon staging was
  migrated to `21`.
- Local staging E2E passed: privacy defaults and update, search while context is
  `none`, no memories with extraction disabled, insight
  `insufficient_evidence`, and privacy preferences in export.
- OpenAPI lint is valid with four pre-existing health-endpoint warnings.

Remaining:

- Mobile privacy center, search, and analysis screens.
- Push notifications, encrypted read cache, full offline, multi-device sync,
  and localization move to the Flutter phase.
- Memory graph and cost/model optimization remain evidence-gated.

## Flutter readiness - after Phase 4B

The backend contract is ready for the next Flutter phase:

- OpenAPI `1.9.0`, schema `25`; Neon staging is migrated to `25`.
- Auth, journal sync, Companion, memory, insights, schedules, consent, export,
  entitlements, journal analysis, privacy preferences, and unified search are
  implemented.
- Mobile work can now start on:
  - privacy center screen,
  - unified search screen,
  - per-entry analysis request, polling, inspection, stale state, and deletion,
  - sensitive memory consent and legal consent screens,
  - session inventory and revoke-all,
  - email verification and password-reset flows,
  - offline L1 and conflict resolution.
- Push notification delivery, encrypted read cache, full offline, multi-device
  sync, and localization are Flutter-native and should be scheduled in the
  Flutter phase.
- Memory graph and cost/model optimization remain evidence-gated and are not
  blockers for Flutter.

## Pre-Beta position

Workstreams from `docs/backend/11-focus-phase.md`:

1. Real embeddings and live model evaluation — local real-provider generation
   and Ollama embeddings pass. Vertex and manual live quality evaluation remain.
2. Scheduled insights MVP addendum — backend, local scheduler, mobile controls,
   and local reminders implemented; hosted scheduler monitoring pending.
3. Staging deployment - Neon schema `25` is applied; no migrations are pending.
   Hosted VPS staging is live at
   `https://api.191.222.34.92.sslip.io/api/v1`; local staging is stopped. GCP
   remains deferred on billing and disabled APIs.
4. Mobile MVP, including memory, insights, schedule controls, privacy center,
   analysis, search, offline L1, and editable profile preferences — code
   complete with partial Galaxy A35 validation.
5. Beta hardening — local backend checks implemented; hosted monitoring and
   clinical review pending. See `docs/backend/16-beta-hardening.md`.
6. Offline-first — backend `GET /journal-changes` and mobile L1 implemented;
   conflict/deletion/device validation pending.

The local staging path is verified and is the active path. The GCP runbook
(`docs/backend/13-staging-runbook.md`) remains available if billing is enabled
later. The next backend focus is mobile integration and the remaining external
gates: crisis-resource review, live model quality review, and public-beta
privacy/legal work.

## Mobile Phase 1 (2026-11-16)

Historical snapshot. Current mobile state is in
`C:\Users\Ridwan\Git-v2\sela-mobile\HANDOFF.md`.

- Repository: `C:\Users\Ridwan\Git-v2\sela-mobile` (local commit `6295147`).
- Visual direction: Dawn Paper — warm gradients, soft orbs, floating pill
  navigation, Plus Jakarta Sans + Lora.
- Phase 1 walking skeleton code is complete:
  GoRouter, auth/session, journal CRUD, search and filters, server-side draft
  autosave, unsaved-changes guard, onboarding, Companion chat, profile, and
  re-authenticated account deletion.
- Verification: `flutter analyze` clean, `flutter test` 12 passing,
  `flutter build web` passing, authenticated flow captured at 390x844.
- Pending: staging deployment (billing), Android emulator/device validation,
  Insights and memory (Phase 2), offline L1 (Phase 3).
- Authoritative mobile docs:
  `C:\Users\Ridwan\Documents\Default Project\sela-documentation\sela-mobile\docs\flutter`.
- The mobile docs package predates the current backend contract. Use the
  repository OpenAPI `1.9.0` until the documentation is reconciled.

## Environment status

Hosted VPS staging is running at handoff (verified 2026-12-02):

- URL: `https://api.191.222.34.92.sslip.io/api/v1`; Caddy has a valid Let's
  Encrypt certificate.
- `GET /api/v1/health/live` returns `{"status":"ok"}`; `/health/ready` returns
  `database: ok`, `migrations: ok`.
- Docker Compose project `sela-vps` runs API, worker, scheduler, Caddy, and
  Ollama `nomic-embed-text`.
- `sela-vps.service` is active and enabled; UFW allows only 22/80/443; 2 GB swap
  is active.
- SMTP uses Brevo. A direct SMTP send from the VPS succeeds; `SMTP_FROM` uses a
  display name and the mailer extracts the bare envelope address.
- Repository on the VPS: `/opt/sela-server`; SSH:
  `ssh -i ~/.ssh/sela_vps_ed25519 root@191.222.34.92`.
- Latest off-box dump:
  `C:\Users\Ridwan\sela-backups\vps\sela-20261201T222254Z.dump`.
- Local staging containers `sela-staging-local-*` are stopped.

To resume local staging:

```powershell
Set-Location "C:\Users\Ridwan\Git-v2\sela-server"
.\scripts\staging-local.ps1 up
```

Stop it when finished:

```powershell
.\scripts\staging-local.ps1 down
```

Local dev without Docker staging:

```powershell
docker compose up -d
go run ./cmd/migrate up

# Terminal 1
go run ./cmd/api

# Terminal 2
go run ./cmd/worker
```

Optional Swagger UI:

```powershell
docker run -d --name sela-swagger -p 8090:8080 `
  -e SWAGGER_JSON=/openapi.yaml `
  -v "${PWD}/docs/shared/openapi.yaml:/openapi.yaml:ro" `
  swaggerapi/swagger-ui
```

Open `http://localhost:8090`.

## Local verification — 2026-11-16

Completed against the frozen Phase 2 code:

- `go test ./...` passed.
- `go test -count=1 -tags=integration ./...` passed (27.7s).
- `gofmt -l .` clean; `go vet ./...` clean.
- Migrations `up` -> `down -all` -> `up` on a disposable database: version 16.
- Container image `sela-server:v0.2.1-local` built.
- Container smoke test `scripts/local-smoke.ps1`:
  health, register, journals, worker, memories, conversation, companion,
  insight accept, account delete, purge, login blocked.
- Mock OpenAI-compatible container test (`scripts/mock-llm.py`, the same
  adapter path used for OpenRouter): memory candidate created, insight
  completed with three evidence sources, account purge completed.
- API logs contain no journal or message content.
- Neon schema dump (53 KB) restored locally: version 16, 18 tables,
  pgvector 0.8.7.

With the built-in fake provider, the insight job fails because it returns a
fixed memory JSON payload. The mock provider and the integration suite cover the
real insight path.

Run the mock provider on the compose network when needed:

```powershell
docker run -d --name sela-mock-llm --network sela-server_default `
  -v "${PWD}/scripts:/app:ro" python:3.13-alpine python /app/mock-llm.py
```

Then start the API with `AI_PROVIDER=openai`,
`AI_BASE_URL=http://sela-mock-llm:9090/v1`, `AI_API_KEY=test`, and
`AI_MODEL=mock-model`.

## Local configuration

`.env` is local, ignored by Git, and contains the current development
credentials. Do not commit it.

Current local state:

- LLM: OpenCode Go OpenAI-compatible endpoint.
- Model: `deepseek-v4.1-flash`.
- Embeddings: Ollama `nomic-embed-text` (768 dimensions) for local staging.
- Database: Neon PostgreSQL with pgvector.
- Safety resources: embedded defaults, flagged as unreviewed.
- `.env.staging` (gitignored): Neon pooled/direct URLs, JWT and rate-limit
  secrets, and OpenRouter `AI_API_KEY`. `VERTEX_PROJECT_ID` is set to
  `sela-513807`.
- `.env.staging.local` (gitignored): local staging overrides.
- gcloud account is authenticated and the active project is `sela-513807`.

Before staging or real journal use:

- use only OpenRouter `deepseek/deepseek-v4.1-flash-1017`,
- keep embeddings on Ollama `nomic-embed-text` for local staging,
- configure reviewed crisis resources,
- configure AI pricing and budgets.

## Selected next-phase architecture

Active path:

- API/worker/scheduler: local Docker
- Database: Neon PostgreSQL with pgvector
- Embeddings: Ollama `nomic-embed-text` at 768 dimensions
- Text generation: OpenRouter `deepseek/deepseek-v4.1-flash-1017`
- Public URL: ngrok
- Target device: Samsung Galaxy A35 (Android)

Deferred path:

- API: Google Cloud Run
- Embeddings: Vertex AI `gemini-embedding-001`
- Setup guide: `docs/backend/12-cloud-run-neon-vertex-setup.md`

Local staging guide:

`docs/backend/15-staging-without-gcp.md`

Local runtime:

- `sela-api`
- `sela-worker`
- `sela-scheduler`
- host Ollama
- ngrok tunnel

## What the next session needs

### Accounts and access

1. Neon project in `aws-ap-southeast-1` (Singapore) with pooled and direct URLs.
2. OpenRouter account, paid credits, key spend limit, and ZDR/no-training
   privacy settings.
3. Ollama for Windows with `nomic-embed-text`.
4. ngrok account/configuration for the HTTPS tunnel.
5. A named reviewer for Indonesian crisis resources.
6. Mobile repository / Flutter project for the Android app.
7. Google Cloud billing only if the deferred GCP path is revived.

### Credentials

Do not send secrets in chat or commit them. Put values in:

- `.env.staging` for staging,
- `.env.staging.local` for local staging,
- Google Secret Manager only if the GCP path is revived.

Required local staging values:

- pooled Neon URL,
- direct Neon URL for migrations,
- JWT access secret,
- rate-limit secret,
- OpenRouter API key.

### Local tooling status

- Docker: installed and running.
- Flutter: `3.47.0` installed; `flutter doctor` reports no issues.
- Android SDK: `36.1.0`; `adb` 1.0.41 is at
  `%LOCALAPPDATA%\Android\Sdk\platform-tools` but not on `PATH`.
- `gcloud`: `593.0.0` installed and authenticated.
- Neon MCP is authenticated to the `ridwanafazn` organization.

## Next steps

1. Follow `docs/backend/39-launch-readiness.md`: clinical crisis review,
   legal/privacy sign-off, hosted observability/alerts, Android device
   validation, payment/premium decision, and external security review. Do not
   start new P4 research. P4.2 is paused; the graph diagnostic is a documented
   no-go.
2. Hosted VPS staging is active at
   `https://api.191.222.34.92.sslip.io/api/v1`; local staging is stopped and is
   only a fallback. Use `ssh -i ~/.ssh/sela_vps_ed25519 root@191.222.34.92` and
   `docker compose -f compose.vps.yml ps` in `/opt/sela-server/deploy/vps`.
3. Verify hosted health frequently:
   `curl -fsS https://api.191.222.34.92.sslip.io/api/v1/health/ready`.
4. Take a hosted backup and copy it off the VPS before schema changes:
   `bash deploy/vps/backup.sh`.
5. Review crisis resources before entering real journal data.
6. Run the live model quality evaluation with DeepSeek and Ollama.
7. Complete the A35 login against the hosted URL and the remaining device gates
   in `sela-mobile/docs/testing/android-device-validation.md`.
8. Keep the GCP path deferred unless hosted VPS capacity or reliability becomes
   insufficient.
9. Complete the external pre-public gates: payment provider, premium limits,
   legal policy review, privacy/terms, crisis review, and penetration test.

## Known gaps

- Mobile app is in `C:\Users\Ridwan\Git-v2\sela-mobile`. Phase 2–4 on-device
  scope is code complete; Galaxy A35 validation is partial. The mobile repo
  pushes to `https://github.com/ridwanafazn/sela-intelligence.git` (repo name
  retained) and `main` is up to date.
- Mobile memory review, insight review, schedule controls, sensitive memory
  consent, editable profile preferences, privacy center, analysis, unified
  search, and offline L1 are implemented. Remaining work is device validation,
  not feature implementation.
- Scheduled insights are implemented in the backend and mobile. The hosted VPS
  scheduler is running; hosted metrics/alerts and full device validation are
  pending.
- Per-entry journal analysis is implemented in the backend and mobile. Device
  validation of request, inspection, stale-state, and delete controls is
  pending.
- Privacy preferences and automatic memory-extraction control are implemented in
  the backend and mobile. Device validation is pending.
- Unified advanced search is implemented in the backend and mobile. Device
  validation is pending.
- Remote push delivery is pending. Local insight reminders and the encrypted
  read cache are implemented; offline L1 is implemented with conflict/deletion
  device tests pending; additional localization and multi-device sync remain.
- Memory graph is implemented. Cost/model optimization remains evidence-gated.
- Sensitive memory consent is implemented in the backend and mobile; device
  validation is pending.
- Prompt v2 is active. Live model quality evaluation remains manual.
- Hosted VPS staging is live at
  `https://api.191.222.34.92.sslip.io/api/v1`; local staging is stopped. GCP
  deployment is deferred; billing and the required GCP APIs are disabled.
- `.env.staging` has `AI_API_KEY`; `VERTEX_PROJECT_ID` is set locally.
- `GET /journal-changes`, mobile encrypted storage/outbox, foreground sync, and
  conflict UI are implemented. Conflict resolution and deletion cleanup still
  need device validation.
- Hosted dashboards and alert routing are pending. VPS health endpoints and
  container logs are available.
- Live model quality evaluation for tone, facts, and hallucination is manual.
- Embedded crisis resources need local clinical review.
- Real semantic retrieval works with Ollama `nomic-embed-text` on the VPS and
  locally.
- OpenRouter handles text generation outside GCP. A Vertex Gemini LLM adapter is
  only required if all journal text must stay inside GCP.
- Email verification, password reset, session inventory, data export,
  adult/legal consent, and entitlement state are implemented.
- Payment provider integration, signed webhooks, premium limit enforcement, and
  admin/support tooling are not implemented. The closed beta is free-only.
- Companion access requests/owner approval are recorded but not implemented.
- Hosted VPS staging is deployed on VPSMurah (2c/4GB/20GB NVMe, Jakarta,
  Ubuntu 26.04) at `https://api.191.222.34.92.sslip.io/api/v1`; the temporary
  `sslip.io` host should be replaced with a custom domain before public beta.
- Verification and reset emails contain raw tokens, not clickable links. Mobile
  has a verification screen that accepts the token, so deep links are an
  optional UX improvement.
- Unverified sessions are locked when `REQUIRE_EMAIL_VERIFICATION=true`; the
  mobile router redirects unverified users to the verification screen.

## Useful docs

- `CHANGELOG.md`
- `docs/README.md`
- `docs/shared/10-product-vision-decisions.md`
- `docs/backend/10-phase-2-freeze.md`
- `docs/backend/11-focus-phase.md`
- `docs/backend/12-cloud-run-neon-vertex-setup.md`
- `docs/backend/13-staging-runbook.md`
- `docs/backend/14-staging-validation.md`
- `docs/backend/15-staging-without-gcp.md`
- `docs/backend/16-beta-hardening.md`
- `docs/backend/17-offline-sync.md`
- `docs/backend/18-prepublic.md`
- `docs/backend/19-journal-analysis.md`
- `docs/backend/20-phase-4b.md`
- `docs/backend/36-long-conversation-quality-evaluation.md`
- `docs/backend/37-graph-go-no-go.md`
- `docs/backend/38-cross-entry-retrieval-expansion.md`
- `docs/backend/39-launch-readiness.md`
- `scripts/staging-preflight.ps1`
- `docs/backend/09-safety-evaluation-cost.md`
- `docs/shared/openapi.yaml`
- `docs/shared/04-database-design.md`
- External mobile docs:
  `C:\Users\Ridwan\Documents\Default Project\sela-documentation\sela-mobile\docs\flutter`

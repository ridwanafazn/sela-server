# Focus Phase — Pre-Beta and Backend Depth

- Starts after: backend `v0.2.0`
- Goal: move from a frozen local backend to a real-provider staging system and
  an online-first mobile MVP.
- Target GCP architecture: Cloud Run (API) + Neon (PostgreSQL/pgvector) +
  Vertex AI (`gemini-embedding-001`, 768 dimensions).
- Verified local staging: Docker API/worker/scheduler + Neon + OpenRouter
  (`deepseek/deepseek-v4.1-flash-1017`) + Ollama (`nomic-embed-text`).
- Target device: Samsung Galaxy A35, Android.
- GCP deployment guide: `docs/backend/12-cloud-run-neon-vertex-setup.md`.
- Local deployment guide: `docs/backend/15-staging-without-gcp.md`.
- GCP is deferred until billing and the required APIs are available. The local
  path is active.

## Session status at handoff

The B1 addendum, local staging path, beta hardening, offline backend,
pre-public backend, Phase 4A journal analysis, Phase 4B privacy/search, and
mobile Phase 2–4 on-device scope are complete. GCP deployment, full Android
device sign-off, payment-provider work, legal review, and external security
review remain. See `HANDOFF.md`.

The mobile app has partial Galaxy A35 validation (install, auth, online/offline
journal create, Companion citations/feedback); remaining device gates are listed
in `sela-mobile/docs/testing/android-device-validation.md`.

RAG production readiness is tracked in
`docs/backend/22-rag-production-readiness-roadmap.md`. P0–P3 engineering work
and P4.1 (citations, feedback, conversation memory) are complete. P4.2
long-conversation model-quality evaluation and the summary/recall ablation are
complete; the graph diagnostic is a documented no-go; cross-entry expansion
adopted synthesis depth 12, with Q052 ranking and personalization still open.
The component audit is in
`docs/backend/21-rag-architecture-and-assessment.md`; the long-conversation
result is in `docs/backend/36-long-conversation-quality-evaluation.md`; the graph
decision is in `docs/backend/37-graph-go-no-go.md`; the cross-entry result is in
`docs/backend/38-cross-entry-retrieval-expansion.md`.

The pre-beta sequence is updated by the 2026-11-21 product vision decisions:

1. Real embeddings and live model evaluation — local real-provider generation
   and Ollama embeddings pass; Vertex and manual quality review remain.
2. Scheduled insights MVP addendum — backend, local scheduler, mobile controls,
   and local reminders complete; hosted scheduler monitoring pending.
3. Staging — local Docker + Neon path complete and running; GCP deferred.
4. Android Flutter MVP — Phase 2–4 on-device scope code complete; partial A35
   validation passed, remaining device gates pending.
5. Beta hardening — local backend checks complete; hosted alerts and clinical
   review remain external.
6. Offline-first journaling — backend and mobile L1 complete; device validation
   pending.

Journal analysis is implemented in Phase 4A after the pre-public gate. Privacy
and unified search are implemented in Phase 4B. See
`docs/backend/19-journal-analysis.md` and `docs/backend/20-phase-4b.md`.

## MVP scope addendum — 2026-11-21

The following items are now MVP and are not part of the frozen `v0.2.0` backend:

- Weekly and monthly scheduled insights with user opt-in. **Backend implemented.**
- User-configurable, timezone-aware schedule preferences. **Backend implemented.**
- Sensitive memory storage with explicit, revocable consent. **Backend implemented.**
- Companion prompt v2 for healthy challenge, adaptive style, and framework
  guidance. **Active; deterministic gates pass.**
- Insight prompt v2 for framework and Life Priority guidance. **Active;
  deterministic gates pass.**
- Mobile memory review, insight review, scheduled insight controls, editable
  profile preferences, privacy center, unified search, and sensitive consent UI.
  **Implemented; device validation pending.**

The decisions are recorded in
`docs/shared/10-product-vision-decisions.md`.

## Ordered workstreams

### 1. Real embeddings and live evaluation

Status: in progress. Prompt v2 is active; real Vertex credentials and live model
evaluation are pending.

Tasks:

- Use the fixed embedding decision: Vertex AI `gemini-embedding-001` at 768
  dimensions. Reopening this requires a new decision record.
- Configure the embedding provider and privacy settings.
- Run `make backfill`.
- Verify vector retrieval against real embeddings.
- Run `make eval`.
- Run a live evaluation with the production model for:
  - Companion relevance,
  - insight evidence accuracy,
  - memory extraction precision,
  - tone and safety,
  - prompt injection,
  - healthy challenge without shaming,
  - adaptive style behavior,
  - framework relevance and user burden,
  - latency and cost.
- Run the live evaluation against the active `prompts/companion/v2.md` and
  `prompts/insight/v2.md`.
- Verify that sensitive memory remains skipped by default and that no sensitive
  content is retrieved without active consent.

Exit gate:

- Retrieval works with real vectors.
- Evaluation report is documented.
- Prompt v2 live quality is reviewed.
- No unapproved provider receives private content.
- Sensitive memory consent policy is verified.

### 1A. Scheduled insights MVP addendum

Status: backend implemented and tested locally. The local Docker scheduler is
running. Mobile schedule controls and local reminders are implemented; hosted
metrics/alerts and full device validation are pending.

Completed:

- User-configurable weekly/monthly schedule preferences.
- Profile-timezone-aware scheduling.
- Explicit opt-in and one-step disable.
- Idempotent schedule changes and fan-out.
- Evidence threshold, ownership filters, and AI budget checks.
- Draft, deleted, rejected, and superseded content exclusion.
- `insufficient_evidence` completion.
- Structured fan-out logs.
- Integration and unit tests for enable, update, disable, duplicate prevention,
  timezone behavior, and weekly generation.

Remaining:

- Configure the production scheduler trigger for `sela-worker -schedules` on the
  hosted VPS; the local Docker scheduler is already running.
- Add full metrics and alerts in beta hardening.
- Complete device validation of the mobile schedule controls and reminders.

Exit gate:

- A user can enable, edit, and disable a weekly or monthly schedule.
- Scheduled generation is idempotent and timezone-aware.
- A scheduled run either produces an evidence-backed insight or returns
  `insufficient_evidence`.
- Budget and ownership rules are enforced.
- No duplicate insight is produced by retries.

### 2. Staging deployment

Status: partially complete. Neon staging is provisioned and migrated to schema
`25`. Local API/worker/scheduler are running and healthy. Cloud Run, Cloud
Scheduler, Secret Manager, and Vertex are blocked by disabled billing and APIs.
See `docs/backend/14-staging-validation.md`.

A non-GCP local staging path is available and verified end to end in
`docs/backend/15-staging-without-gcp.md`:
Docker API/worker/scheduler, Neon, OpenRouter DeepSeek, Ollama embeddings, and
ngrok. Real-provider results: 3 embeddings at 768 dimensions, 8 memory
candidates, 1 insight, Companion reply, schedule/consent lifecycle, account
purge, and a working tunnel health check.

Completed:

- Neon PostgreSQL with pgvector provisioned.
- Staging schema migrated to version `25`.
- Local API and worker smoke test against Neon:
  - auth,
  - journal -> worker,
  - Companion,
  - memory,
  - insight,
  - scheduled insight enable/disable,
  - sensitive memory consent and revocation,
  - account deletion and purge,
  - log redaction.
- Container image built.
- Staging preflight script added.

Remaining:

- Activate billing for `sela-513807`.
- Enable Cloud Run, Artifact Registry, Cloud Build, Secret Manager, Cloud
  Scheduler, and Vertex AI APIs.
- Fill `AI_API_KEY`. `VERTEX_PROJECT_ID` is set locally to `sela-513807` and
  still must be provided to the deployed environment.
- Provide reviewed crisis resources.
- Deploy API, worker, migration job, and scheduler trigger.
- Run staging smoke test with `-WorkerMode GCloud`.
- Verify backup/restore, AI budgets, and live model evaluation.

Exit gate:

- Staging URL is stable.
- Worker processes jobs reliably.
- Account deletion is verified on staging.
- Logs contain no journal or message content.

### 3. Mobile MVP — online first

Status: code complete; partial Galaxy A35 validation passed. The online flows,
memory review, insights, schedules, sensitive consent, profile editing, and
account deletion are implemented. Remaining work is device validation, not
feature implementation.

Order:

1. Auth and secure token storage.
2. Journal list, editor, detail, draft, search, and a small optional guided
   prompt set.
3. Companion chat.
4. Memory review, sources, correction, rejection, and deletion.
5. Insight polling, evidence, feedback, and "Bahas dengan Companion".
6. Scheduled insight opt-in, schedule editing, disable, and review.
7. Sensitive memory consent and revocation.
8. Editable profile preferences and account deletion.
9. Error, loading, and empty states.

Exit gate:

- A user can complete the core reflection loop from mobile.
- A user can review memory, review insights, and manage a scheduled insight.
- A user can grant and revoke sensitive memory consent.
- A user can edit language, timezone, display name, and communication style.
- Tokens refresh safely.
- Account deletion removes local session state.

### 4. Beta hardening

Status: local backend hardening implemented. Hosted monitoring and clinical
review remain external gates. See `docs/backend/16-beta-hardening.md`.

Completed:

- Health gates for migration state, job backlog, failed jobs, due schedules,
  AI failures, and budget usage.
- AI usage and cost report without content.
- Backup and restore verification with PostgreSQL 17 + pgvector.
- Incident runbook.
- Security and log-redaction checklist.
- Rate-limit baseline.
- Stale-memory inspection.
- Scheduled insight metrics available through job and schedule queries/logs.

Remaining:

- Hosted metrics dashboards and alert routing, deferred with GCP.
- Local clinical review of crisis resources.
- Live model quality evaluation.
- External penetration test before public beta.
- Privacy policy, data export scope, age gating, and account-deletion
  disclosure.

### 5. Offline-first journaling

Status: backend endpoint and mobile offline L1 implemented. Partial A35
validation passed for offline create/reconnect; update/delete, conflict UI, and
deletion cleanup still need device validation. See
`docs/backend/17-offline-sync.md`.

Completed:

- `GET /journal-changes`.
- `updated_at, id` cursor pagination.
- Tombstones for deleted journals.
- Draft inclusion.
- Ownership isolation.
- Conflict rules documented and covered by existing `If-Match` behavior.
- Integration coverage for pagination, ordering, tombstones, drafts, and
  cross-user isolation.

Remaining mobile work:

- Device validation of offline update/delete and conflict resolution.
- Device validation of logout/account-deletion cleanup.
- Long offline queue and multi-device sync testing.

### 6. Pre-public backend

Status: core security/compliance backend implemented. Commercial and legal
provider gates remain. See `docs/backend/18-prepublic.md`.

Completed:

- Email verification and resend.
- Password reset with all-session revocation.
- Session inventory, single-session revoke, and revoke-others.
- Synchronous user data export without credential material.
- Adult confirmation and legal acceptance with version checks.
- Provider-independent free/premium entitlement state.
- Manual support commands for entitlement lookup/grant/revoke.
- File/SMTP email delivery abstraction.

External gates:

- Payment provider, checkout, signed webhooks, invoices, refunds.
- Premium limit enforcement.
- Admin roles/API and support console.
- Self-declared age confirmation to formal legal policy.
- Privacy policy, terms, and deletion disclosure.
- Crisis-resource review.
- External penetration test.

### 7. Phase 4A - per-entry journal analysis

Status: backend and mobile implemented. Device validation of request, loading,
inspection, stale-state, and delete controls is pending. See
`docs/backend/19-journal-analysis.md`.

Completed:

- Migration `19` with `journal_analyses`.
- `POST /journals/{journalId}/analysis`.
- `GET /journals/{journalId}/analysis`.
- `DELETE /journals/{journalId}/analysis`.
- `GET /journal-analysis-jobs/{jobId}`.
- Idempotent asynchronous job with `analysis_created`,
  `insufficient_evidence`, `journal_changed`, and `budget_exhausted` outcomes.
- One analysis per journal version, separate from the journal.
- Stale marker when the journal has changed.
- Analysis prompt `journal_analysis/v1`.
- Budget, rate-limit, usage, export, deletion, and ownership coverage.
- Unit and integration tests.

Remaining:

- Device validation of mobile request, loading, inspection, stale-state, and
  delete controls.
- Analysis history or comparison UI if product evidence supports it.
- Premium entitlement enforcement if analysis becomes a paid capability.

### 8. Phase 4B - privacy center and advanced search

Status: backend and mobile implemented. Device validation of the privacy center
and search screens is pending. See `docs/backend/20-phase-4b.md`.

Completed:

- Migration `20` with `privacy_preferences`.
- `GET` and `PUT /me/privacy`.
- AI context modes `none`, `journals`, and `journals_and_memories`.
- Automatic memory-extraction preference and worker enforcement.
- Companion retrieval enforcement.
- Insight evidence enforcement.
- Migration `21` with generated search vectors and GIN indexes.
- `GET /search` across journals, memories, insights, and analyses.
- Per-type filtering, per-type limit, ranked snippets, and cross-user isolation.
- Privacy preferences included in data export.

Deferred or pending validation:

- Privacy center screen: implemented; device validation pending.
- Search screen: implemented; device validation pending.
- Push notifications: local insight reminders implemented; remote delivery
  pending.
- Encrypted read cache: implemented.
- Full offline-first and multi-device sync: L1 implemented; conflict and
  multi-device validation pending.
- Additional localization: pending.

Evidence-gated:

- Memory graph: implemented.
- Cost and model optimization: pending.

## Required inputs

### Immediate

| Input | Needed for | Free option | Notes |
|---|---|---|---|
| Vertex embedding credentials | Real retrieval | No | Fixed decision: `gemini-embedding-001` at 768 dimensions. Requires a GCP project, region, billing, and ADC/service account. |
| Neon project or PostgreSQL URL | Staging database | Neon free tier | Need pooled and direct URLs for pgvector. |
| Hosting project and billing | API + worker | Limited free tiers | Worker must be long-running, not request-only. |
| Production LLM key and budget | Real staging responses | No | OpenRouter or OpenCode paid inference; not the Go coding plan. |
| Named safety reviewer | Crisis resources | No | Indonesian resources and escalation copy must be reviewed. |
| Email delivery relay | Verification and reset email | Limited free tiers | SMTP credentials; the file outbox is local-development only. |

### Mobile and beta

Completed:

- Mobile repository and Flutter project.
- App identifier and signing keys.
- Client email-verification and password-reset screens.
- Mobile per-entry analysis request, inspection, stale-state, and delete screens.
- Mobile privacy center, unified search, and notification permission screens.

Still needed:

- Google Play developer account for closed testing.
- Privacy policy URL and support email.
- Account deletion disclosure URL.
- Reviewed copy for sensitive memory consent and revocation.
- Reviewed copy for scheduled insight opt-in, cadence, and disable behavior.
- Payment provider account and product decision (Midtrans, Xendit, or Play
  Billing); the current beta is free-only.
- Admin/support tooling scope for entitlement, Companion access, and account
  operations.
- Final terms, privacy policy, and age-assurance policy.

### Operations

- Observability provider choice and privacy-redaction policy.
- Backup destination and retention window.
- Per-user and global monthly AI budget limits.

## Secret handling

Do not paste secrets into chat or commit them. Store credentials in `.env`
locally and in the hosting provider's secret manager for staging. `.env` is
ignored by Git.

# SELA API Contract

Version: 1.7

Status: P0 decisions locked, with 2026-11-21 product vision, pre-public,
Phase 4A, and Phase 4B decisions

> Scope note: scheduled insight preferences and sensitive memory consent are
> part of the MVP contract. Per-entry journal analysis is post-MVP; its backend
> contract is now implemented. Insight feedback remains `confirm`, `correct`,
> or `reject`; "explore further" is a Companion flow, not a fourth feedback
> action. See `10-product-vision-decisions.md`.

## 1. Purpose

This document defines the conventions that govern the SELA HTTP API.

It explains authentication, authorization, response envelopes, errors, pagination, idempotency, rate limits, versioning, and AI generation behavior.

It does **not** duplicate the endpoint inventory. The endpoint inventory, request schemas, response schemas, and examples live in:

`docs/shared/openapi.yaml`

## 2. Canonical Contract

`openapi.yaml` is the single machine-readable API contract.

Rules:

- If this document and `openapi.yaml` disagree, `openapi.yaml` wins.
- Backend and mobile implementations MUST be generated from, or verified against, `openapi.yaml`.
- Endpoint tables MUST NOT be maintained in this document.
- A new endpoint is not part of the contract until it exists in `openapi.yaml` and passes contract validation.
- Proposed endpoints MUST be clearly marked as proposed and MUST NOT be presented as implemented.

## 3. API Style

- REST over HTTPS.
- JSON request and response bodies.
- Versioned base path: `/api/v1`.
- Resource-oriented paths.
- Stable resource identifiers.
- Explicit pagination for collections.
- Explicit idempotency for expensive or retry-sensitive writes.
- Consistent error responses.
- No internal provider payloads, prompts, stack traces, or database errors in responses.

## 4. Authentication and Authorization

The API uses short-lived JWT access tokens and rotating refresh tokens.

### Access Token

Authenticated requests use:

```http
Authorization: Bearer <access_token>
```

The backend MUST validate:

- Signature.
- Expiration.
- Issuer.
- Audience.
- Session identifier.
- Revocation state where applicable.

### Refresh Token

Refresh tokens are opaque, stored as hashes, rotated on use, and grouped into a token family for reuse detection.

Refresh-token reuse MUST revoke the token family.

### Logout

Logout revokes the current session. Local client cleanup MUST still occur if the network request fails.

### Authorization

Every user-owned resource MUST be scoped to the authenticated user.

Ownership is enforced by the backend, never by a client-supplied user ID.

For resources not owned by the caller, the API SHOULD return `404 Not Found` rather than revealing their existence.

### Account Deletion

Account deletion requires re-authentication, deactivates the account immediately, and schedules asynchronous data purge.

A wrong password returns `403 INVALID_PASSWORD` and MUST NOT revoke the current
session or deactivate the account. Only a successful re-authentication may
revoke sessions and enqueue the purge job.

## 5. Response Envelope

### Success

Single resource:

```json
{
  "data": {}
}
```

Collection:

```json
{
  "data": [],
  "pagination": {
    "next_cursor": null,
    "has_more": false
  }
}
```

### Error

```json
{
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "The request is invalid.",
    "details": [
      {
        "field": "email",
        "code": "INVALID_EMAIL",
        "message": "Enter a valid email address."
      }
    ],
    "request_id": "request-id"
  }
}
```

`details` is always an array. It MAY be empty when no field-level detail exists.

## 6. Error Model

The canonical error codes are:

| Code | Typical status | Meaning |
|---|---|---|
| `VALIDATION_ERROR` | 400 | Invalid request or field values |
| `UNAUTHENTICATED` | 401 | Missing, invalid, or expired credentials |
| `INVALID_CREDENTIALS` | 401 | Login or re-authentication failed |
| `INVALID_PASSWORD` | 403 | Re-authentication failed on an authenticated action; the session remains valid |
| `NOT_FOUND` | 404 | Resource does not exist or is not owned by the caller |
| `CONFLICT` | 409 | State conflict |
| `VERSION_CONFLICT` | 409 | Journal version does not match the current server version |
| `IDEMPOTENCY_KEY_REUSED` | 409 | Same key used with a different request body |
| `ACCOUNT_DELETION_PENDING` | 409 | Account is already being deleted |
| `PRECONDITION_REQUIRED` | 428 | Required If-Match header is missing |
| `PAYLOAD_TOO_LARGE` | 413 | Request exceeds the allowed size |
| `UNSUPPORTED_MEDIA_TYPE` | 415 | Unsupported content type |
| `RATE_LIMITED` | 429 | Rate limit exceeded |
| `INTERNAL_ERROR` | 500 | Unexpected server error |
| `UPSTREAM_UNAVAILABLE` | 502 or 503 | AI or dependency unavailable |
| `UPSTREAM_TIMEOUT` | 504 | AI or dependency timed out |

Rules:

- Clients MUST branch on `code`, not on the human-readable message.
- Messages MUST be safe to display and MUST NOT reveal internal details.
- `request_id` MUST be returned for unexpected errors.
- Validation details MUST identify the field when possible.

## 7. Pagination

Collections use opaque cursor pagination.

Rules:

- Default limit: 20.
- Maximum limit: 100.
- Response exposes `next_cursor` and `has_more`.
- The response does not repeat the request limit.
- Ordering MUST be stable and documented per collection.
- Cursors MUST be opaque to clients.
- Deleted records MUST NOT reappear on later pages.
- Invalid cursors return `400 VALIDATION_ERROR`.

Journals order by `entry_date DESC, id DESC`.

Journal changes order by `updated_at ASC, id ASC` for synchronization.

Conversations order by `updated_at DESC, id DESC`.

Messages use a `before` cursor and return messages in ascending chronological order for rendering.

Memories and insights order by `created_at DESC, id DESC`.

## Steps

`/steps` holds what a person chose to try, typed by hand or saved from an
insight effort. A step is `open`, `done`, or `dropped`; an open one is `due`
three days after it was saved or postponed with `later`. There are no counts,
scores, or streaks. Insights read the newest steps under the same AI context
setting as journals.

## 8. Idempotency

Expensive or retry-sensitive writes use:

```http
Idempotency-Key: <uuid>
```

The OpenAPI contract marks which operations require the header.

Scheduled insight generation is also retry-sensitive. Schedule creation and
schedule changes MUST be idempotent and MUST NOT create duplicate jobs or
insights.

Rules:

- The key is scoped to the authenticated user and operation.
- The same key with the same request body returns the original result.
- The same key with a different request body returns `409 IDEMPOTENCY_KEY_REUSED`.
- Keys expire after 24 hours.
- The backend MUST NOT create duplicate messages, jobs, or insights because of a retry.
- A retry after an AI timeout MUST reuse the same key.

## 9. Rate Limits

Initial limits are engineering defaults, not contractual quotas:

| Operation | Initial limit |
|---|---|
| Login | 5 per minute per IP and 10 per hour per account |
| Registration | 3 per hour per IP |
| Refresh | 30 per minute per IP |
| Journal writes | 60 per minute per user |
| Companion messages | 30 per minute per user |
| Insight generation | 5 per hour and 20 per day per user |
| Account deletion re-authentication | 5 per hour per user |

Rate-limited responses use `429 RATE_LIMITED` and SHOULD include `Retry-After`.

Limits MUST be enforced server-side. Client-side limits are only a UX aid.

## 10. Versioning and Deprecation

- The base path is `/api/v1`.
- Additive changes MAY be released within `v1`.
- Breaking changes require `/api/v2`.
- Deprecated operations SHOULD return `Deprecation` and `Sunset` headers.
- The mobile application MUST tolerate unknown response fields.
- Removing or renaming a field is a breaking change unless the field was documented as experimental.

## 11. AI Generation Behavior

### Companion Messages

Companion responses are synchronous.

The backend MUST:

- Persist the user message before or atomically with generation coordination.
- Use the `Idempotency-Key` header to prevent duplicate user messages.
- Apply explicit timeouts.
- Return a safe error if generation fails.
- Allow the client to retry with the same key.
- Store nothing for a send that gets no reply, whether generation failed or the
  client closed the request: the client keeps the text and sends it again. A
  crisis message is never canceled.

The response MUST NOT expose:

- System prompts.
- Retrieved context internals.
- Provider request or response payloads.
- Token-level provider metadata beyond approved usage fields.

Companion citations MAY expose only approved journal metadata:

- journal ID;
- entry date;
- title;
- a bounded snippet.

Retrieval scores, full journal content, memory content, and internal prompt
assembly MUST NOT be exposed.

### Companion Feedback

`POST /messages/{messageId}/feedback` appends an assessment for an owned
assistant message.

Rules:

- `helpful` is required.
- `source_correct` is optional and only accepted when the message has journal
  sources.
- Feedback is append-only; the newest record is used for reporting.
- Feedback MUST NOT store prompt or journal content.
- A user message, a deleted conversation, or another user's message returns
  `404`.

### Insight Generation

Insight generation is asynchronous.

The flow is:

1. Client submits a generation request with `Idempotency-Key`.
2. API returns `202 Accepted` with a job identifier and status URL.
3. Client polls the documented job-status operation.
4. Job completes with either an insight or an explicit `insufficient_evidence` outcome.
5. Client stops polling on a terminal state.

Polling guidance:

- Start after the server-provided `retry_after_seconds`.
- Exponential backoff up to 30 seconds.
- Stop after 10 minutes of foreground polling and show a manual refresh action.
- Stop polling when the application is backgrounded.
- Do not create a second job to replace a slow job.

When evidence is insufficient, the system MUST NOT fabricate an insight.

### Scheduled Insights

Weekly and monthly scheduled insights are MVP.

The contract exposes:

- `GET /insight-schedule` to read the current schedule.
- `PUT /insight-schedule` to enable or update a weekly or monthly schedule.
- `DELETE /insight-schedule` to disable the schedule.
- A `budget_blocked` field in the schedule response.

Rules:

- The schedule is timezone-aware and uses the profile timezone.
- Scheduled generation uses the same evidence threshold and job status model as
  on-demand generation.
- Enabling a schedule requires explicit user action.
- A schedule change MUST NOT create duplicate jobs or insights.
- In-app delivery is required. Push notification delivery is a separate
  decision.
- Per-entry journal analysis is a post-MVP contract delivered in Phase 4A; it
  is not part of the MVP scope table.

### Insight Feedback

Insight feedback actions remain:

- `confirm`
- `correct`
- `reject`

"Explore further" is a client action that starts a Companion conversation with
the insight context. It is not a fourth feedback action in the API.

### Sensitive Memory Consent

Sensitive memory extraction and retrieval require explicit, revocable consent.

The contract exposes:

- `GET /memory-consent` to read the current consent state.
- `PUT /memory-consent` with `{"granted": true}` or `{"granted": false}` to
  grant or revoke consent.

Memory responses include `sensitivity` with `normal` or `sensitive`. Sensitive
memories are excluded from Companion and Insight retrieval when consent is
absent, expired, or revoked.

## 12. Health

Health endpoints are:

- `GET /health/live`
- `GET /health/ready`

Liveness confirms that the process is running.

Readiness confirms that the service can serve traffic and MAY check bounded dependencies such as the database and migrations.

Health responses MUST NOT expose secrets or internal infrastructure details.

## 13. Offline Journal Synchronization

The mobile client MAY maintain an encrypted local journal database and an outbox for offline writing.

Contract requirements:

- Every journal includes a monotonically increasing `version`.
- `PATCH /journals/{journalId}` and `DELETE /journals/{journalId}` require `If-Match` with the last known version.
- A missing `If-Match` returns `428 PRECONDITION_REQUIRED`.
- A stale version returns `409 VERSION_CONFLICT`.
- `POST /journals` requires `Idempotency-Key` so an offline create can be retried safely.
- `GET /journal-changes` returns journal changes ordered by `updated_at` and `id`, including tombstones. The backend implements this endpoint; see `docs/backend/17-offline-sync.md`.
- A deleted change has `deleted_at` set and `journal` set to `null`.
- The change cursor is opaque.
- The client MUST NOT silently overwrite a newer server version. It must preserve the local content as a conflict copy or ask the user to resolve it.
- Local journal content MUST be encrypted at rest.
- The encryption key MUST be stored in the platform secure store.
- Local journal data and keys MUST be removed on logout and after account deletion.
- Drafts MUST NOT be sent to AI processing until they are published and synchronized as active.

## 14. Pre-public Account Security

Rules for the account security endpoints defined in `openapi.yaml`:

- Email verification and password-reset tokens are single-use, time-limited,
  and stored only as hashes.
- Password reset requests return the same response for known and unknown
  emails.
- Confirming a password reset revokes every active session.
- Session inventory responses MUST NOT include refresh-token hashes.
- Data export MUST NOT include password hashes, refresh-token hashes, or
  single-use token hashes.
- Adult confirmation and legal acceptance record the accepted document
  version; a stale version is rejected.
- Entitlement state is provider-independent. Premium enforcement is not part
  of this contract phase.

## 15. Journal Analysis

Rules for the per-entry analysis endpoints defined in `openapi.yaml`:

- Analysis applies to one owned, published journal entry.
- `POST /journals/{journalId}/analysis` requires `Idempotency-Key` and returns
  `202` with a job identifier.
- A journal version can have one stored analysis. A duplicate request returns
  `409` until the analysis is deleted or the journal is updated.
- Drafts return `409`.
- `GET /journals/{journalId}/analysis` returns the newest analysis and marks it
  stale when the journal version has changed.
- `DELETE /journals/{journalId}/analysis` deletes stored analyses and cancels
  pending jobs without changing the journal.
- Job outcomes are `analysis_created`, `insufficient_evidence`,
  `journal_changed`, and `budget_exhausted`.
- Only the requested entry is used. No memory, conversation, or cross-entry
  retrieval is allowed.
- Analysis content is stored separately, is immutable, and is included in the
  user data export.

## 16. Privacy and Search

Privacy rules:

- `GET /me/privacy` returns effective AI context and memory-extraction
  preferences plus the current legal and sensitive-memory consent summary.
- `PUT /me/privacy` accepts partial updates.
- `ai_context_mode` is `none`, `journals`, or `journals_and_memories`.
- `none` disables journal, conversation, and memory context for Companion and
  insight generation.
- `journals` allows journals and conversations but excludes memories.
- `memory_extraction_enabled=false` skips automatic memory extraction.
- Existing data is retained when a preference changes.
- Per-entry analysis remains an explicit request for one entry.

Search rules:

- `GET /search` requires `q` between 2 and 200 characters.
- `types` defaults to journals, memories, insights, and analyses.
- `limit` is per type, between 1 and 20, default 10.
- Search is ranked by PostgreSQL full-text rank and returns plain-text snippets.
- Draft journals are included; tombstones are excluded.
- Every query is scoped to the authenticated user.
- Search is discovery, not pagination for export or synchronization.

## Themes

Themes are the subjects a user keeps writing about.

- Extraction is off until `theme_extraction_enabled` is true and
  `ai_context_mode` is not `none`.
- `GET /themes` counts published journals only and returns the writing dates, so
  the client can draw them without loading every journal. Journal responses do
  not carry themes.
- Sensitive themes are stored only with sensitive memory consent and are left
  out of `GET /themes` when that consent is revoked.
- The user's changes win. A removed link, a deleted theme, and a renamed or
  merged name are all remembered, so extraction does not undo them.

## 17. Contract Governance

Before an endpoint is considered implementation-ready:

- It exists in `openapi.yaml`.
- It has an `operationId`.
- It declares authentication requirements.
- It declares request and response schemas.
- It declares relevant 4xx responses.
- It has at least one realistic example.
- It passes OpenAPI 3.1 validation.
- It has a backend contract test.
- Mobile DTO fixtures are checked against the schema.

CI MUST run OpenAPI validation on every pull request.

## 15. Change Management

Changes affecting the following MUST be reviewed across backend and mobile:

- API contract.
- Authentication.
- Authorization.
- Database schema.
- Journal ownership and privacy.
- Memory extraction and retrieval.
- AI response behavior.
- Account deletion.
- User-facing product modules.

The backend repository owns the canonical shared contract. The mobile repository references it and MUST NOT redefine it.

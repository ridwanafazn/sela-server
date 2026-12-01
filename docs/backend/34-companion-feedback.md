# Companion Feedback (P4.1b)

Date: 2026-12-01
Status: P4.1b implemented. P4.1c conversation memory is complete; see
`docs/backend/35-conversation-memory.md`.
Scope: backend `sela-server`.

## 1. Objective

Collect lightweight user feedback on Companion answers so retrieval and prompt
quality can be evaluated from real usage without storing prompt or journal
content in logs.

## 2. API

`POST /messages/{messageId}/feedback`

Request:

```json
{
  "helpful": true,
  "source_correct": true
}
```

Rules:

- `helpful` is required.
- `source_correct` is optional.
- `source_correct` is only accepted when the assistant message has journal
  sources.
- User messages, deleted conversations, and other users' messages return
  `404`.
- Feedback is append-only; the newest record per message is used for reporting.

Response:

```json
{
  "data": {
    "id": "…",
    "message_id": "…",
    "helpful": true,
    "source_correct": true,
    "created_at": "2026-12-01T…"
  }
}
```

## 3. Storage

Migration `24` creates `message_feedback`:

- `id` uuid;
- `message_id` uuid, FK to messages, cascade delete;
- `user_id` uuid, FK to users, cascade delete;
- `helpful` boolean, not null;
- `source_correct` boolean, nullable;
- `created_at` timestamptz.

Indexes:

- `(message_id, created_at DESC)`;
- `(user_id, created_at DESC)`.

No prompt, journal, memory, or answer text is stored in this table. The answer
is already in `messages`; feedback only references its message ID.

## 4. Privacy

- Feedback never logs or stores prompt/journal content.
- The endpoint returns 404 for messages not owned by the caller or in a deleted
  conversation.
- Only assistant messages can receive feedback.
- `source_correct` is rejected when the answer has no sources, preventing
  meaningless labels.
- Account export includes `message_feedback` rows.
- Account deletion cascades through message/user foreign keys.

## 5. Retrieval evaluation export

`sela-ops feedback -days 30 -json` exports the newest feedback per message with:

- feedback ID;
- message ID;
- helpful;
- source_correct;
- created_at;
- source journal IDs from the stored assistant-message metadata.

It does not export journal content, prompts, or message text. This is sufficient
to correlate source correctness with retrieved journal IDs for offline
retrieval evaluation.

## 6. Metrics

- `message_feedback_total{helpful, source_correct}` counts submissions.
  `source_correct` is `true`, `false`, or `unset`.
- Existing citation coverage/source metrics remain unchanged.

## 7. Limitations

- Feedback is append-only; the latest row wins for reporting.
- There is no free-text feedback field yet.
- `source_correct` verifies the source set, not which individual source was
  used. Exact attribution remains a later evaluation step.
- Feedback does not automatically change retrieval ranking; it is an evidence
  source for offline evaluation and future tuning.

## 8. Implementation

- `migrations/000024_message_feedback.up.sql`
- `internal/modules/conversation/model.go`
- `internal/modules/conversation/dto.go`
- `internal/modules/conversation/handler.go`
- `internal/modules/conversation/service.go`
- `internal/modules/conversation/repository.go`
- `internal/app/app.go`
- `internal/modules/prepublic/repository.go`
- `cmd/ops/main.go`
- `test/integration/feedback_test.go`
- `docs/shared/openapi.yaml`
- `docs/shared/06-api-contract.md`
- `docs/shared/04-database-design.md`

## 9. Verification

Executed on 2026-12-01:

```powershell
go test ./...
go vet ./...
go test -count=1 -tags=integration ./test/integration
npx --yes @redocly/cli@2.78.0 lint docs/shared/openapi.yaml
```

Result:

- Unit tests, full integration suite, and OpenAPI validation pass.
- `TestCompanionFeedbackFlow` covers valid feedback, append-only history,
  invalid targets, source-correct validation, and cross-user isolation.
- Neon staging is at schema `25`.
- `sela-ops feedback -days 30 -json` returns `[]` because no feedback has been
  submitted in staging yet; the export path is operational.

## 10. Next

P4.1c is complete: see `docs/backend/35-conversation-memory.md`.

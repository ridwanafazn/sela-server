# Companion Citations (P4.1a)

Date: 2026-12-01
Status: P4.1a implemented. P4.1b feedback and P4.1c conversation memory
remain pending.
Scope: backend `sela-server`.

## 1. Objective

Make Companion answers inspectable by returning approved journal source
metadata with the assistant message. This is the first step of P4.1, not a
claim that every returned source was used in the answer.

## 2. API response

`assistant_message.sources` is an optional array:

```json
{
  "assistant_message": {
    "id": "…",
    "role": "assistant",
    "content": "…",
    "created_at": "2026-12-01T…",
    "sources": [
      {
        "journal_id": "…",
        "date": "2026-01-19",
        "title": "Jalan pagi",
        "snippet": "Aku berjalan pagi selama dua puluh menit. Pikiran terasa lebih tenang…"
      }
    ]
  }
}
```

Rules:

- maximum five journal sources per response;
- one source per journal, even if retrieval returned multiple chunks;
- snippet is bounded to 240 runes and whitespace is collapsed;
- `title` is nullable;
- sources are omitted when there are none.

The same source payload is stored in `messages.metadata` and returned by
`GET /conversations/{id}/messages`, so history remains inspectable.

## 3. Privacy and contract

Approved citation fields:

- journal ID;
- entry date;
- title;
- bounded snippet.

Never exposed:

- retrieval scores or rank internals;
- full journal content beyond the snippet;
- memory content;
- prompts or provider payloads.

Journal citations are not gated by memory consent. `ai_context_mode` still
controls whether journals are retrieved at all.

API contract:

- `docs/shared/openapi.yaml` (`CompanionSource`, `Message.sources`)
- `docs/shared/06-api-contract.md` (approved citation fields)

This is an additive v1 change; clients must tolerate unknown fields.

## 4. Metrics

- `generation_citation_coverage_total{operation="companion",covered}` counts
  successful regular Companion responses with at least one journal source.
- `generation_citation_sources{operation="companion"}` is a histogram of the
  number of journal sources attached to a response.

The safety escalation path is not part of the citation coverage
denominator because it does not use retrieval.

## 5. Limitations

- Sources are **retrieved context**, not verified inline citations. The model
  may ignore some of them.
- The response does not include memory sources yet.
- The first implementation does not measure whether the answer actually used a
  source. That requires P4.1b feedback/source-correctness and a later
  attribution evaluation.
- Citation coverage is therefore an inspectability metric, not a faithfulness
  score.

## 6. Implementation

- `internal/modules/conversation/model.go` — `SourceView`, `MessageView.sources`.
- `internal/modules/conversation/service.go` — bounded source assembly,
  metadata persistence, citation metrics.
- `internal/modules/conversation/repository.go` — include metadata when listing
  messages.
- `internal/modules/conversation/citations_test.go` — dedupe, cap, snippet,
  metadata parsing.
- `test/integration/companion_test.go` — API source payload, idempotent replay,
  and stored-history coverage.
- `docs/shared/openapi.yaml` — schema.
- `docs/shared/06-api-contract.md` — approved fields.

## 7. Verification

Executed on 2026-12-01:

```powershell
go test ./internal/modules/conversation
go test ./internal/platform/httpx
go test ./...
go vet ./...
go test -count=1 -tags=integration -run '^TestCompanionIncludesJournalSources$' ./test/integration -v
go test -count=1 -tags=integration ./test/integration
npx --yes @redocly/cli@2.78.0 lint docs/shared/openapi.yaml
```

Result:

- Unit tests pass.
- Full integration suite passes, including source payload, idempotent replay,
  and stored-history retrieval.
- OpenAPI is valid; Redocly reports only the pre-existing server/4xx warnings.

## 8. Next

- P4.1b: helpful/not-helpful and source-correct feedback, stored without
  prompt/journal content in logs.
- P4.1c: rolling conversation summary and message embeddings.
- Later: memory citations and actual citation-use attribution.

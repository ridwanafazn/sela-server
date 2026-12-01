# Log Privacy Audit

Date: 2026-12-01
Status: Complete. Gate 0 log item is green.
Scope: API, worker, provider adapters, database query logging, metrics/usage.

## 1. Purpose

Verify that journal content, memory content, prompts, conversation messages, and
request bodies do not reach application logs. This is the Gate 0 item:

> No journal or message content appears in logs.

## 2. Method

1. Reviewed logger construction and all HTTP logging middleware.
2. Reviewed database logging configuration.
3. Searched log call sites for content-bearing fields (`content`, `prompt`,
   `query`, `message`, `journal`, `memory`, `body`, `text`).
4. Reviewed provider error handling to confirm response bodies are not logged.
5. Reviewed metrics and AI usage events for content leakage.
6. Added a regression test for the HTTP access log.

## 3. Findings

| Surface | What is logged | Content risk |
|---|---|---|
| HTTP access log | request_id, trace_id, method, route template, status, latency | None; query string and body are omitted |
| HTTP error log | request_id and error string for 5xx | Low; error strings are content-free by design |
| Panic recovery | request_id, panic type, stack | None; request body is not included |
| GORM/database | No SQL logging; GORM logger is `Silent` | None; SQL parameters cannot reach logs |
| Journal embedding | journal_id, status, version, chunk count, model, tokens | None |
| Memory embedding | memory_id, model, counts | None |
| Memory extraction | source_type, source_id, model, prompt_version, token/count metrics | None |
| Journal analysis | job_id, analysis_id, journal_id, version, model, tokens | None |
| Companion | conversation_id, user_id, model, token counts, retrieval counts, intent, safety level/category | None |
| Provider adapters | status code, error category, token usage | None; response body is not logged |
| AI usage/metrics | aggregate tokens, cost, latency, counts | None |

## 4. Evidence

Key files:

- `internal/platform/logger/logger.go`
- `internal/platform/httpx/middleware.go`
- `internal/platform/httpx/router.go`
- `internal/platform/database/database.go`
- `internal/modules/conversation/service.go`
- `internal/modules/journal/embedding.go`
- `internal/modules/memory/embedding.go`
- `internal/modules/memory/extraction.go`
- `internal/modules/ai/openai.go`
- `internal/modules/ai/vertex.go`
- `internal/platform/aiusage/aiusage.go`

Regression test:

- `internal/platform/httpx/log_privacy_test.go`
- Verifies a query-string marker and a JSON body marker never appear in the
  access log while the request event and route remain visible.

## 5. Verification

Commands run:

```powershell
go test ./internal/platform/httpx -run TestAccessLogDoesNotContainRequestContent -v
go test ./...
go vet ./...
```

Result: all pass.

## 6. Residual risk and guardrails

- Error strings on 5xx responses are logged. A future error must not wrap
  journal, memory, prompt, or provider response body text.
- Do not enable GORM parameter logging (`Info`/`Debug`) in any environment that
  handles real journals.
- Do not add request-body or query-string logging to the access middleware.
- Provider response bodies must stay out of logs; log status/category only.
- Re-run this audit when adding a new AI path, job type, or HTTP middleware.

## 7. Result

Gate 0 log item: **pass**.

- No journal or message content was found in logging code.
- The access-log regression test passes.
- The database logger is silent by construction.
- The remaining Gate 0 items are external: clinical crisis-resource review and
  external penetration testing.

# Backend Audit Snapshot

Date: 2026-12-02
Commit baseline: `42360d1` (backend audit docs; account fix `ac3a3d7`)
Contract: OpenAPI `1.9.0`
Database: schema `25`, 27 tables
API size: 36 paths, 56 operations

## 1. Scope

This document is the current backend-only audit: features, users, ERD, stack,
libraries, folder layout, environment matrix, validation, deployment services,
and known gaps. The mobile client is out of scope.

## 2. Features and route map

| Domain | Routes |
|---|---|
| Health | `GET /health/live`, `GET /health/ready` |
| Auth | `POST /auth/register`, `POST /auth/login`, `POST /auth/refresh`, `POST /auth/logout`, `POST /auth/email-verification/confirm`, `POST /auth/email-verification/resend`, `POST /auth/password-reset/request`, `POST /auth/password-reset/confirm`, `GET /auth/sessions`, `DELETE /auth/sessions/{sessionId}`, `DELETE /auth/sessions` |
| Profile / account | `GET /me`, `PATCH /me`, `DELETE /me`, `GET /me/consents`, `PUT /me/consents`, `GET /me/entitlements`, `GET /me/export`, `GET /me/privacy`, `PUT /me/privacy` |
| Journal | `GET /journals`, `POST /journals`, `GET /journal-changes`, `GET /journals/{journalId}`, `PATCH /journals/{journalId}`, `DELETE /journals/{journalId}`, `POST /journals/{journalId}/analysis`, `GET /journals/{journalId}/analysis`, `DELETE /journals/{journalId}/analysis`, `GET /journal-analysis-jobs/{jobId}` |
| Search | `GET /search` |
| Companion | `GET /conversations`, `POST /conversations`, `GET /conversations/{conversationId}`, `PATCH /conversations/{conversationId}`, `DELETE /conversations/{conversationId}`, `GET /conversations/{conversationId}/messages`, `POST /conversations/{conversationId}/messages`, `POST /messages/{messageId}/feedback` |
| Memory | `GET /memories`, `GET /memories/{memoryId}`, `PATCH /memories/{memoryId}`, `DELETE /memories/{memoryId}`, `POST /memories/{memoryId}/feedback`, `GET /memory-consent`, `PUT /memory-consent` |
| Insight | `GET /insights`, `POST /insights`, `GET /insight-jobs/{jobId}`, `GET /insight-schedule`, `PUT /insight-schedule`, `DELETE /insight-schedule`, `GET /insights/{insightId}`, `DELETE /insights/{insightId}`, `POST /insights/{insightId}/feedback` |

Implemented capabilities:

- Email verification gate and locked unverified sessions.
- Rotating refresh sessions, session inventory, revoke one/all.
- Journal drafts, publishing, search, filters, pagination, optimistic
  concurrency, idempotency, tombstones, and offline `journal-changes`.
- Companion citations, helpful/source-correct feedback, safety handling, rolling
  summaries, message embeddings, rename, and delete.
- Memory extraction, review, correction, rejection, deletion, source provenance,
  conflicts, sensitive consent, and embeddings.
- On-demand and scheduled weekly/monthly insights with evidence and feedback.
- Per-entry asynchronous journal analysis with stale detection.
- Unified search across journals, memories, insights, and analyses.
- Privacy context modes, data export, account deletion/purge.
- AI usage/cost events and per-user/global monthly budgets.

Not implemented yet:

- Payment/premium checkout and enforcement.
- Companion owner-approval gate.
- Admin UI/API; manual operations use `sela-ops`.
- FCM/APNs push.
- English localization.
- Clinical, legal, and external security sign-off.

## 3. User types

| Type | Access |
|---|---|
| Anonymous | Health, register, login, refresh, verification confirm, password-reset request/confirm |
| Registered unverified | `GET /me`, resend verification, logout, and session routes; other protected routes return `403 EMAIL_NOT_VERIFIED` |
| Verified free | All application features; default entitlement `plan=free`, `status=active` |
| Premium entitlement | Schema and manual `sela-ops grant` exist; enforcement is not implemented |
| Deletion pending | Deactivated immediately; sessions revoked; purge job queued |
| Deleted | Login/refresh blocked; user-owned data purged by the worker |
| Operator | No in-app admin role. `sela-ops` supports `health`, `usage`, `feedback`, `stale-memories`, `user`, `grant`, `revoke` |

## 4. ERD

Full conceptual schema: `docs/shared/database-erd.dbml`. SQL migrations are
authoritative.

```mermaid
erDiagram
    users ||--|| profiles : has
    users ||--|| user_entitlements : has
    users ||--|| privacy_preferences : has
    users ||--o{ auth_sessions : owns
    users ||--o{ auth_tokens : owns
    users ||--o{ journals : writes
    journals ||--o{ journal_embeddings : derives
    journals ||--o{ journal_analyses : analyzes
    users ||--o{ conversations : owns
    conversations ||--o{ messages : contains
    messages ||--o{ message_feedback : receives
    conversations ||--o{ conversation_summaries : summarizes
    messages ||--o{ message_embeddings : derives
    users ||--o{ personal_memories : owns
    personal_memories ||--o{ memory_sources : supported_by
    personal_memories ||--o{ memory_conflicts : conflicts
    personal_memories ||--o{ memory_embeddings : derives
    users ||--o{ memory_consents : grants
    users ||--o{ insights : owns
    insights ||--o{ insight_evidence : cites
    insights ||--o{ insight_feedback : receives
    users ||--|| insight_schedules : configures
    users ||--o{ scheduled_jobs : owns
    users ||--o{ ai_usage_events : generates
    users ||--o{ idempotency_keys : replays
    journals ||--o{ memory_sources : source
    messages ||--o{ memory_sources : source
    journals ||--o{ insight_evidence : evidence
    messages ||--o{ insight_evidence : evidence
    personal_memories ||--o{ insight_evidence : evidence
    scheduled_jobs ||--o{ idempotency_keys : job
```

Table groups:

- Identity: `users`, `profiles`, `auth_sessions`, `auth_tokens`,
  `auth_rate_limits`, `user_entitlements`, `privacy_preferences`.
- Journal: `journals`, `journal_embeddings`, `journal_analyses`.
- Companion: `conversations`, `messages`, `message_feedback`,
  `conversation_summaries`, `message_embeddings`.
- Memory: `personal_memories`, `memory_sources`, `memory_conflicts`,
  `memory_embeddings`, `memory_consents`.
- Insight: `insights`, `insight_evidence`, `insight_feedback`,
  `insight_schedules`.
- Operations: `scheduled_jobs`, `idempotency_keys`, `ai_usage_events`.

## 5. Stack and libraries

| Layer | Choice |
|---|---|
| Language | Go 1.26.11 |
| HTTP | Gin 1.12.0 |
| Database | Neon PostgreSQL 17 + pgvector |
| ORM/driver | GORM 1.31.2 + pgx 5.10.0 |
| Migrations | golang-migrate 4.19.1 |
| Auth | JWT HS256 access token + opaque rotating refresh token; Argon2id |
| Text AI | OpenRouter OpenAI-compatible adapter |
| Embeddings | Ollama `nomic-embed-text`, 768 dimensions |
| Jobs | PostgreSQL `scheduled_jobs` with `FOR UPDATE SKIP LOCKED` |
| Rate limits | PostgreSQL with HMAC-hashed subjects |
| Search | PostgreSQL full-text search + pgvector |
| Email | Brevo SMTP via `net/smtp` |
| Deploy | Docker Compose, Caddy, systemd, UFW |
| CI | GitHub Actions |
| Contract | OpenAPI 3.1 |
| Observability | JSON logs, `/metrics`, `sela-ops`; Prometheus/Grafana artifacts not deployed |

Direct libraries:

- `gin-gonic/gin` — routing and middleware.
- `gorm.io/gorm`, `gorm.io/driver/postgres`, `jackc/pgx/v5` — persistence.
- `golang-migrate/migrate/v4` — schema migrations.
- `golang-jwt/jwt/v5` — access tokens.
- `go-playground/validator/v10` — request validation.
- `joho/godotenv` — local env loading.
- `google/uuid` — identifiers.
- `golang.org/x/crypto` — Argon2id.
- `golang.org/x/oauth2` — optional Vertex embedding adapter.
- `getkin/kin-openapi` — contract/response validation in integration tests.
- Standard library `net/smtp`, `log/slog`, `net/http`.

No LangChain, Redis client, Kafka client, Elasticsearch client, or object-storage
SDK is used in production.

## 6. Folder layout

```text
cmd/
  api/            HTTP API
  worker/         background jobs and backfills
  scheduler/      weekly/monthly insight fan-out
  migrate/        migration runner
  ops/            health, usage, feedback, user, grant, revoke CLI
  healthcheck/    container healthcheck

internal/
  app/            dependency wiring and all routes
  config/         environment loading and validation
  modules/        auth, user, account, journal, journalanalysis,
                  conversation, memory, insight, privacy, search,
                  prepublic, job, ai
  platform/       database, health, httpx, logger, mailer,
                  observability, ratelimit, safety, aiusage
  shared/         errors, auth context, pgvector, prompts,
                  token budget, query helpers

migrations/       000001-000025 SQL migrations + embedded runner
prompts/          versioned companion, insight, memory, analysis prompts
deploy/vps/       Compose, Caddyfile, env example, systemd, backup
ops/              Prometheus and Grafana artifacts
scripts/          staging, smoke, backup, restore, security scan
test/             integration and evaluation suites
docs/             canonical backend and shared documentation
```

## 7. Environment matrix

`deploy/vps/.env.vps.example` contains 48 deployment keys. The Go config loader
supports 79 keys; 34 additional keys are optional tuning with defaults. The
example also contains two Caddy-only keys (`SELA_DOMAIN`, `ACME_EMAIL`) and one
reserved key not read by the Go config (`APP_BASE_URL`).

### Deployment keys in the example (48)

| Group | Count | Variables |
|---|---:|---|
| App / Caddy | 6 | `APP_NAME`, `APP_ENV`, `APP_PORT`, `APP_BASE_URL`, `SELA_DOMAIN`, `ACME_EMAIL` |
| Neon database | 7 | `DATABASE_URL`, `DATABASE_URL_UNPOOLED`, `DATABASE_MAX_OPEN_CONNS`, `DATABASE_MAX_IDLE_CONNS`, `DATABASE_CONN_MAX_LIFETIME`, `DATABASE_CONN_MAX_IDLE_TIME`, `DATABASE_PING_TIMEOUT` |
| Auth / JWT / rate limit | 7 | `JWT_ACCESS_SECRET`, `JWT_ISSUER`, `JWT_AUDIENCE`, `JWT_ACCESS_TTL`, `JWT_REFRESH_TTL`, `RATE_LIMIT_SECRET`, `RATE_LIMIT_TRUSTED_PROXY_HOPS` |
| AI / embeddings | 17 | `AI_PROVIDER`, `AI_BASE_URL`, `AI_API_KEY`, `AI_MODEL`, `AI_TIMEOUT`, `AI_MAX_RETRIES`, `AI_INPUT_COST_PER_MILLION`, `AI_OUTPUT_COST_PER_MILLION`, `AI_EMBEDDING_COST_PER_MILLION`, `AI_USER_MONTHLY_BUDGET_USD`, `AI_GLOBAL_MONTHLY_BUDGET_USD`, `EMBEDDING_PROVIDER`, `EMBEDDING_BASE_URL`, `EMBEDDING_API_KEY`, `EMBEDDING_MODEL`, `EMBEDDING_DIMENSION`, `EMBEDDING_TIMEOUT` |
| Email / Brevo | 7 | `EMAIL_PROVIDER`, `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM`, `REQUIRE_EMAIL_VERIFICATION` |
| Logging / health / metrics | 3 | `LOG_LEVEL`, `LOG_FORMAT`, `METRICS_TOKEN` |
| Safety | 1 | `SAFETY_RESOURCES_FILE` |

### Optional tuning not in the example (34)

- HTTP: `HTTP_READ_TIMEOUT`, `HTTP_WRITE_TIMEOUT`, `HTTP_IDLE_TIMEOUT`,
  `HTTP_SHUTDOWN_TIMEOUT`, `HTTP_MAX_BODY_BYTES`.
- Health: `HEALTH_CHECK_TIMEOUT`.
- Rate limits: `RATE_LIMIT_LOGIN_PER_MINUTE_IP`,
  `RATE_LIMIT_LOGIN_PER_HOUR_ACCOUNT`, `RATE_LIMIT_REGISTER_PER_HOUR_IP`,
  `RATE_LIMIT_REFRESH_PER_MINUTE_IP`, `RATE_LIMIT_JOURNAL_PER_MINUTE`,
  `RATE_LIMIT_COMPANION_PER_MINUTE`, `RATE_LIMIT_INSIGHT_PER_HOUR`,
  `RATE_LIMIT_INSIGHT_PER_DAY`, `RATE_LIMIT_ACCOUNT_DELETE_PER_HOUR`,
  `RATE_LIMIT_PASSWORD_RESET_PER_HOUR_IP`,
  `RATE_LIMIT_PASSWORD_RESET_PER_HOUR_ACCOUNT`,
  `RATE_LIMIT_EMAIL_VERIFICATION_PER_HOUR_USER`,
  `RATE_LIMIT_EXPORT_PER_HOUR_USER`, `RATE_LIMIT_ANALYSIS_PER_HOUR`,
  `RATE_LIMIT_ANALYSIS_PER_DAY`.
- Vertex fallback: `VERTEX_PROJECT_ID`, `VERTEX_REGION`,
  `VERTEX_EMBEDDING_MODEL`, `VERTEX_BASE_URL`.
- AI resilience: `AI_CIRCUIT_FAILURE_THRESHOLD`, `AI_CIRCUIT_OPEN_DURATION`,
  `AI_RETRY_BUDGET_PER_MINUTE`.
- Email file fallback: `EMAIL_OUTBOX_DIR`.
- Legal versions: `TERMS_VERSION`, `PRIVACY_VERSION`.
- Worker: `WORKER_CONCURRENCY`.
- Retrieval cache: `RETRIEVAL_CACHE_TTL`, `RETRIEVAL_CACHE_MAX_ENTRIES`.

The active VPS values are:

- `AI_PROVIDER=openai`, `AI_BASE_URL=https://openrouter.ai/api/v1`,
  `AI_MODEL=deepseek/deepseek-v4.1-flash-1017`.
- `EMBEDDING_PROVIDER=openai`,
  `EMBEDDING_BASE_URL=http://ollama:11434/v1`,
  `EMBEDDING_MODEL=nomic-embed-text`, `EMBEDDING_DIMENSION=768`.
- `EMAIL_PROVIDER=smtp`, `SMTP_HOST=smtp-relay.brevo.com`,
  `REQUIRE_EMAIL_VERIFICATION=true`.
- `AI_USER_MONTHLY_BUDGET_USD=5`, `AI_GLOBAL_MONTHLY_BUDGET_USD=20`.

## 8. Request and response validation

There is no Zod in Go. The equivalents are:

1. `go-playground/validator/v10` through Gin `binding` tags on DTOs. There are
   23 tagged fields across auth, account, conversation, insight, journal, and
   memory requests.
2. Service-level business validation: password rules, confirmation tokens,
   ownership, state transitions, evidence thresholds, and rate limits.
3. PostgreSQL constraints: foreign keys, CHECK constraints, uniqueness, and
   partial indexes.
4. OpenAPI 3.1 as the response/request contract.

Response validation is strong in tests: every integration request passes through
`validateResponseContract`, which uses `kin-openapi` to validate the actual
status, headers, and JSON body against `docs/shared/openapi.yaml`.
`TestRoutesMatchOpenAPI` also fails if a registered Gin route is missing from the
contract.

Limitations:

- OpenAPI request validation is not enforced at runtime; Gin binding and service
  validation are the runtime gate.
- Response validation happens in integration tests, not in production.
- OpenAPI lint is valid with four known warnings: two placeholder server URLs and
  two health operations without a documented 4XX response.
- Not every endpoint has an exhaustive negative-path test; coverage is strongest
  for auth, account deletion, journals, companion, memory, insights, analysis,
  search, idempotency, and ownership.

## 9. Where to see all endpoints

The Express-style route table is in:

```text
internal/app/app.go
```

Start at `func BuildRouter` (line 49). Public auth routes start at `authGroup`
(line 222); protected routes start at `protected` (line 230). Base health,
metrics, middleware, and `/api/v1` grouping are in:

```text
internal/platform/httpx/router.go
```

The machine-readable contract is:

```text
docs/shared/openapi.yaml
```

Useful command:

```powershell
Select-String -Path internal/app/app.go -Pattern 'authGroup\.|protected\.|api\.(GET|POST|PUT|PATCH|DELETE)'
```

## 10. Account deletion re-authentication fix

The mobile client treats HTTP `401` as an expired session. The backend previously
returned `401 UNAUTHENTICATED` for a wrong password on `DELETE /me`, so the client
cleared tokens even though the session was still valid.

The fix:

- Wrong password on `DELETE /me` now returns `403 INVALID_PASSWORD`.
- The current session is not revoked and the account is not deactivated.
- Only a successful re-authentication revokes sessions and enqueues the purge.
- Integration coverage checks the `403` code and verifies `GET /me` still
  returns `200` after the wrong password.
- OpenAPI and the API contract now document `INVALID_PASSWORD` and the
  session-preserving behavior.

## 11. Known gaps

- No automated off-box backup schedule; Neon free history is six hours.
- No hosted alerting; only health endpoints, logs, and `/metrics`.
- No managed secret store; `.env.vps` is permission `600`.
- No container registry/CD; images are built locally and loaded over SSH.
- VPS disk is about 78% full; old images should be pruned.
- `APP_BASE_URL` is in the example but unused by the Go config.
- `sslip.io` is a temporary hostname.
- Payment/premium enforcement, Companion owner approval, admin UI/API, and push
  delivery remain unimplemented.

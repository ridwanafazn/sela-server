# Lightweight Backend Decisions

Date: 2026-12-02
Status: Accepted for the free closed beta
Scope: backend and hosting decisions, excluding OpenRouter and VPS cost

## 1. Current baseline

SELA uses a modular monolith on one VPS:

- Go API, worker, scheduler, and migration runner in one Docker image.
- Neon PostgreSQL with pgvector.
- OpenRouter for text generation (paid, excluded from this decision).
- Ollama `nomic-embed-text` for 768-dimensional embeddings.
- Brevo SMTP for verification and password-reset email.
- Caddy with Let's Encrypt for HTTPS.
- GitHub Actions for CI.
- Docker Compose and systemd on the VPS.

There is no Redis, Kafka, RabbitMQ, Elasticsearch, object storage, LangChain,
Kubernetes, or Cloud Run in the active deployment.

## 2. Decisions

| Component | Decision | Reason | Revisit when |
|---|---|---|---|
| Redis | Do not add | PostgreSQL already backs jobs, rate limits, idempotency, and search; the retrieval cache is optional and disabled by default | API latency or database load shows a real cache bottleneck |
| Kafka / RabbitMQ | Do not add | `scheduled_jobs` with `FOR UPDATE SKIP LOCKED`, retries, and stale-lock recovery is enough for the current job volume | Job throughput or multi-service fan-out exceeds PostgreSQL queue capacity |
| Elasticsearch | Do not add | PostgreSQL full-text search plus pgvector covers journals, memories, insights, and analyses | Search relevance or query latency fails measured targets |
| S3 / Cloudflare R2 | Do not add yet | Data export is JSON; no media or large object storage is required; backups are copied off-box manually | Backups need automated object storage or media uploads are added |
| LangChain / LangGraph | Rejected for production | Hand-written provider adapters and versioned prompt files are smaller, easier to test, and avoid a large dependency; see `30-langchain-assessment.md` | A measured orchestration need cannot be met by the current adapters |
| Kubernetes | Do not add | One VPS and Compose are enough for a closed beta | Multi-node availability or independent scaling is required |
| Cloud Run / GCP | Deferred, not rejected | Billing and required APIs were unavailable; VPS staging is live and cheaper to operate now | Hosted VPS reliability, capacity, or compliance requires GCP |
| Auth0 / Clerk | Do not add | Self-hosted Argon2id, JWT access tokens, and rotating refresh sessions are implemented and tested | Enterprise SSO or managed identity becomes a product requirement |
| Managed secret manager | Deferred | `.env.vps` is permission `600` on a single-tenant VPS | More operators, multiple environments, or compliance requires managed secrets |
| Prometheus / Grafana | Artifacts exist, not deployed | A 4 GB VPS should not host the full stack alongside Ollama; health endpoints and logs are available | A free hosted metrics tier or an 8 GB host is available |
| APM / Sentry | Deferred | Structured logs, request IDs, `/metrics`, and `sela-ops` cover the first beta | Error diagnosis needs cross-service traces or alerting |
| FCM / APNs | Deferred | Mobile uses local insight reminders; no remote push provider is configured | Notifications must arrive without opening the app |
| Payment provider | Deferred | The closed beta is free-only; no checkout or premium enforcement | A paid launch is approved |
| Admin UI / API | Deferred | `sela-ops` provides manual health, usage, feedback, user, grant, and revoke operations | Support volume requires a reviewed owner-only interface |
| CDN / WAF | Deferred | Caddy, UFW, rate limits, and a single API origin are enough for the closed beta | Public traffic, abuse, or static asset volume requires edge protection |

## 3. Next lightweight actions

1. Add a scheduled `pg_dump` and copy the dump off-box; Neon free history is
   only six hours.
2. Add a free uptime monitor against `/api/v1/health/ready`.
3. Prune old Docker images; the 20 GB VPS is about 78% full.
4. Replace `sslip.io` with a custom domain before public beta.
5. Keep Neon Free until the database approaches 1 GB or six-hour recovery is
   insufficient.
6. Watch the Brevo free daily quota; it is enough for auth email only.
7. Remove or wire `APP_BASE_URL`; it is currently present in the example but not
   read by the Go config.
8. Do not add Redis, Kafka, Elasticsearch, or object storage until a measured
   bottleneck justifies the operational cost.

## 4. Free-tier limits observed on 2026-12-02

| Service | Observed limit / state |
|---|---|
| Neon | Plan `free_v3`; 0.25 CU; 1 GB branch limit; 6-hour history retention; database about 11 MB |
| Brevo | Free plan; daily sending quota is sufficient for verification/reset during closed beta |
| Let's Encrypt | Free certificate via Caddy |
| `sslip.io` | Free temporary hostname; replace before public beta |
| Ollama | `nomic-embed-text` uses about 284 MB RAM; 768 dimensions |
| GitHub Actions | Free for the public repository |
| VPS disk | 20 GB, about 78% used, about 4.1 GB free; prune images regularly |

OpenRouter and the VPS are intentionally excluded from the free-tier decision.

# Reliability, Load, Cost, and Caching

Date: 2026-11-23
Status: P3.2 complete.
Scope: backend `sela-server`.

## 1. Objective

Keep the service stable and affordable under real traffic without hiding
provider failures or creating unbounded retry cost.

## 2. Circuit breaker and retry budget

Implemented in `internal/modules/ai/resilience.go`.

| Setting | Default | Meaning |
|---|---:|---|
| `AI_CIRCUIT_FAILURE_THRESHOLD` | 5 | Consecutive provider failures before opening |
| `AI_CIRCUIT_OPEN_DURATION` | 30s | Cooldown before a half-open probe |
| `AI_RETRY_BUDGET_PER_MINUTE` | 60 | Shared process retry tokens |
| `AI_MAX_RETRIES` | 3 | Per-request retry cap |

Behavior:

- Provider 5xx, timeout, and rate-limit failures count toward the breaker.
- Authentication failures count; invalid client requests do not open it.
- While open, requests fail fast with `ai: provider circuit is open`.
- One half-open probe is allowed after cooldown; success closes the breaker.
- Retries consume the shared token bucket. When exhausted, the request returns
  `ai: retry budget exhausted` instead of sleeping and retrying indefinitely.
- The breaker is process-local. API and worker instances keep separate state.

This bounds retry amplification: a provider outage cannot turn every request
into a fixed number of retries with no ceiling.

## 3. Worker concurrency

`WORKER_CONCURRENCY` defaults to `4`. Each consumer claims with a distinct
worker ID and the queue already uses `FOR UPDATE SKIP LOCKED`, so consumers do
not process the same job concurrently.

- `sela-worker` runs `RunConcurrent`.
- `-once` drains sequentially for deterministic local checks.
- `-backfill` and `-backfill-memory` enqueue work; they do not process it.

## 4. Caching

### Retrieval cache

`RETRIEVAL_CACHE_TTL` is `0` by default (disabled). When enabled:

- the key is a SHA-256 of user ID, normalized query, date range, and limit;
- raw user IDs, queries, journal text, and prompts are never stored in logs;
- the cache is process-local, bounded by `RETRIEVAL_CACHE_MAX_ENTRIES`, and has
  a short TTL;
- every cached result is user-scoped; there is no cross-user sharing;
- cache hits avoid query embedding, retrieval queries, and reranking.

Enable only with a short TTL, for example:

```env
RETRIEVAL_CACHE_TTL=30s
RETRIEVAL_CACHE_MAX_ENTRIES=1000
```

Journal edits can make a cached result stale until the TTL expires. Keep the TTL
short, or leave the cache disabled for strict freshness.

### Embedding cache

Unchanged text is not re-embedded:

- journal jobs are keyed by content hash, model, and chunking version;
- `journal_embeddings` and `memory_embeddings` store content hashes;
- a content change creates a new job; a status-only change does not force
  re-embedding;
- retrieval misses reuse stored vectors instead of recalculating them.

### Provider prompt cache

OpenAI-compatible providers may cache stable prompt prefixes automatically. The
application does not store prompts or provider cache keys. Prompt caching is a
provider capability, not an application cache.

## 5. Load test

Harness: `test/integration/load_test.go`, gated by `LOAD_TEST=1`.

```powershell
docker compose up -d postgres
$env:LOAD_TEST = "1"
go test -count=1 -tags=integration -run '^TestCompanionLoad$' ./test/integration -v -timeout 5m
```

Result on the local disposable database with fake LLM and fake embeddings:

| Metric | Result |
|---|---:|
| Target QPS | 20 |
| Achieved QPS | 18.4 |
| Requests | 92 |
| Error rate | 0.000 |
| p50 | 19.6ms |
| p95 | 33.6ms |
| p99 | 41.0ms |
| Cost per 1,000 requests (fake prices) | $1.34 |

This measures HTTP, auth, retrieval orchestration, generation orchestration,
usage recording, persistence, and response latency. It does not measure external
provider latency.

Report: `test/eval/reports/load-test.md`.

## 6. Connection-pool sizing

Current defaults:

```env
DATABASE_MAX_OPEN_CONNS=10
DATABASE_MAX_IDLE_CONNS=5
DATABASE_CONN_MAX_LIFETIME=30m
DATABASE_CONN_MAX_IDLE_TIME=5m
WORKER_CONCURRENCY=4
```

Rules for Neon:

- Use the pooled connection URL for the API.
- Keep API `DATABASE_MAX_OPEN_CONNS` below the Neon compute connection limit.
- Account for worker concurrency: each consumer may hold a connection.
- Use the direct URL only for migrations.
- Increase pool size only after measuring latency and connection saturation.
- The local 20 QPS test passed with a 4-connection test pool; it is not a
  production capacity claim.

## 7. Cost guard and budget alerts

Existing controls:

- `AI_USER_MONTHLY_BUDGET_USD` and `AI_GLOBAL_MONTHLY_BUDGET_USD` are enforced in
  Companion, insight, analysis, and memory extraction before provider calls.
- `ai_cost_usd_total` exposes estimated cost by operation.
- Prometheus rule `SelaHighAICostRate` warns when estimated cost exceeds
  `$5/hour`; tune the threshold to the current budget.
- Retry budget limits retry-driven cost spikes.

Cost per 1,000 requests can be computed from:
`sum(ai_cost_usd_total) / sum(ai_usage_events_total) * 1000`.

## 8. Failure injection

```powershell
go test ./internal/modules/ai -run 'TestCircuitBreaker|TestRetryBudget|TestOpenAICircuitOpen|TestOpenAIRetryBudget' -v
go test -count=1 -tags=integration -run '^TestWorkerRunConcurrentClaimsEachJobOnce$' ./test/integration -v
go test -count=1 -tags=integration -run '^TestCompanionLoad$' ./test/integration -v  # with LOAD_TEST=1
```

The tests verify:

- a breaker opens after consecutive failures and recovers after cooldown;
- an open circuit stops provider requests;
- a retry budget stops retries and bounds provider hits;
- concurrent workers claim each job exactly once;
- the load path meets the local target with no errors.

## 9. Definition of Done

- [x] Circuit breaker for LLM and embedding providers.
- [x] Retry budget and bounded fallback behavior.
- [x] Load test at target QPS.
- [x] Connection-pool sizing documented and tested locally.
- [x] Worker concurrency and `SKIP LOCKED` tested.
- [x] Privacy-safe retrieval cache.
- [x] Embedding reuse for unchanged text.
- [x] Cost metrics, budget alerts, and cost per 1,000 requests.
- [x] Failure-injection tests.

## 10. Remaining risks

- Circuit breaker and retry budget are process-local; API and worker do not
  share state.
- The load test uses fake providers and a local database; it is not a hosted
  capacity or external-provider latency test.
- Retrieval cache is disabled by default; enabling it trades freshness for
  latency and cost.
- Provider prompt caching behavior depends on the provider and is not guaranteed.
- P3.3 still needs backup/restore, rollback, and hosted staging deployment.

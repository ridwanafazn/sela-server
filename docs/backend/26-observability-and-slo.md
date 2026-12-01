# Observability and SLOs

Date: 2026-11-23
Status: P3.1 complete.
Scope: backend `sela-server`.

## 1. Objective

Make retrieval, generation, provider failures, latency, and cost visible enough
to operate a staging and production service.

## 2. Endpoints

| Endpoint | Purpose |
|---|---|
| `GET /metrics` | Prometheus text exposition |
| `GET /api/v1/metrics` | Same exposition under the API prefix |
| `GET /api/v1/metrics/alerts` | In-process staging alert evaluation |

`METRICS_TOKEN` optionally protects these endpoints. When set, callers must send
`Authorization: Bearer <token>`. Metrics contain counts, durations, status
classes, route templates, operations, providers, and models. They never contain
journal content, prompts, memory text, user IDs, or conversation text.

Restrict the metrics endpoint at the network layer in production. The token is a
second line of defense, not a replacement for network policy.

## 3. Metrics

| Metric | Type | Labels | Meaning |
|---|---|---|---|
| `http_requests_total` | counter | route, route_class, method, status, status_class | HTTP requests |
| `http_request_duration_seconds` | histogram | route, route_class, method | HTTP latency |
| `retrieval_duration_seconds` | histogram | kind | Journal or memory retrieval latency |
| `retrieval_requests_total` | counter | kind, outcome | Success, empty, or error |
| `retrieval_candidates` | histogram | kind, channel | Candidate counts for text, vector, date, or hybrid |
| `retrieval_sources` | histogram | kind | Sources returned |
| `retrieval_errors_total` | counter | kind, stage | Retrieval channel failures |
| `retrieval_temporal_total` | counter | kind | Temporal queries |
| `generation_duration_seconds` | histogram | operation | Companion generation latency |
| `generation_errors_total` | counter | operation, error_category | Generation failures |
| `generation_sources` | histogram | operation | Journal + memory sources supplied |
| `generation_context_coverage_total` | counter | operation, covered | Whether any source was supplied |
| `generation_citation_coverage_total` | counter | operation, covered | Whether the Companion response contains at least one journal source |
| `generation_citation_sources` | histogram | operation | Number of journal sources attached to a Companion response |
| `message_feedback_total` | counter | helpful, source_correct | Companion feedback submissions; source_correct is true, false, or unset |
| `generation_conversation_summary_total` | counter | operation, used | Whether a rolling conversation summary was included |
| `generation_recalled_messages` | histogram | operation | Number of older messages recalled by message embedding |
| `ai_usage_events_total` | counter | operation, success | AI usage events |
| `ai_tokens_total` | counter | operation, type | Input/output tokens |
| `ai_cost_usd_total` | counter | operation | Estimated cost |
| `provider_duration_seconds` | histogram | operation, provider | Provider latency |
| `provider_errors_total` | counter | operation, provider, error_category | Provider failures |

`route_class="ai"` covers Companion, insight, and journal-analysis routes;
`route_class="api"` covers the rest. The HTTP latency SLO applies to
`route_class="api"`; AI generation has its own latency SLO.

## 4. SLOs

| SLO | Target | Error budget / note |
|---|---:|---|
| API availability | **99.5% monthly** | 0.5% error budget, about 3h 39m per 30-day month |
| API p95 latency (`route_class=api`) | **≤ 1s** | Excludes AI generation |
| Journal retrieval p95 | **≤ 500ms** | Per-user filtered retrieval |
| Companion generation p95 | **≤ 15s** | Provider-dependent |
| Journal empty-retrieval rate | **< 20%** | Answerable queries should not return empty |
| Provider error rate | **< 5%** | 5xx/provider failures |

These are beta targets. Revisit after staging traffic and model changes.

## 5. Tracing

There is no external OpenTelemetry collector yet. The service uses structured
log tracing:

- `X-Request-ID` is assigned at the HTTP boundary.
- The same value is emitted as `trace_id` in HTTP, retrieval, generation, and AI
  usage logs.
- Retrieval logs include candidate counts, temporal range, returned sources,
  and duration.
- AI usage logs include operation, provider, model, success, and latency.
- `GET /metrics` provides aggregate counters; logs provide per-request
  correlation.

A future P3.2/P3.3 change can add an OpenTelemetry exporter without changing
the log correlation contract.

## 6. Dashboard and alerts

Files:

- `ops/grafana/sela-observability.json`
- `ops/prometheus/alerts.yml`
- `ops/prometheus/prometheus.yml`

The Grafana dashboard covers request rate, API p95, 5xx rate, retrieval p95,
empty retrieval, generation p95, provider error rate, and estimated AI cost per
hour.

Alerts mirror the in-process rules; the cost-rate alert is Prometheus-only:

| Alert | Condition |
|---|---|
| `SelaAPIDown` | `up == 0` for 2m |
| `SelaHighHTTPErrorRate` | 5xx rate > 5% for 5m |
| `SelaHighHTTPP95` | API p95 > 1s for 10m |
| `SelaHighRetrievalP95` | journal retrieval p95 > 500ms for 10m |
| `SelaHighEmptyRetrieval` | journal empty rate > 20% for 10m |
| `SelaHighProviderErrorRate` | provider error rate > 5% for 5m |
| `SelaHighGenerationP95` | Companion p95 > 15s for 10m |
| `SelaHighAICostRate` | estimated AI cost > $5/hour for 15m |

Config:

```env
METRICS_TOKEN=replace-with-a-long-random-token
```

Run Prometheus locally with the repository rules, or copy the rules into the
hosted Prometheus. Import the Grafana JSON and select the Prometheus data
source.

## 7. Runbooks

### Retrieval failure

1. Check `retrieval_errors_total{kind="journal"}` and
   `retrieval_errors_total{kind="memory"}`.
2. Find the affected `trace_id` in logs and inspect the failure stage:
   `text`, `vector`, `date`, `hybrid`, or `query_embedding`.
3. If the vector/embedding provider is down, confirm text fallback is serving
   and alert the provider owner.
4. Verify `journal_embeddings` and `memory_embeddings` counts and the last
   embedding job.
5. If embeddings are missing after a schema or model change, run:
   `sela-worker -backfill` and `sela-worker -backfill-memory`.

### Provider failure

1. Check `ai_usage_events_total{success="false"}` and
   `provider_errors_total`.
2. Identify the operation and error category; do not log prompt content.
3. Confirm the provider status page and API key/quota.
4. Retry policy is bounded; if failures continue, fail closed to a 503 and
   surface the retryable error.
5. Pause non-critical background jobs if the provider is degraded.
6. P3.2 will add the circuit breaker and retry budget.

### High latency

1. Check `http_request_duration_seconds` by `route_class`.
2. Check `retrieval_duration_seconds` and `provider_duration_seconds`.
3. Compare against database pool saturation and worker concurrency.
4. If generation is slow but retrieval is normal, treat it as a provider
   incident.
5. If retrieval is slow, inspect plan/index state with the P2.1/P2.3 reports.

### High empty retrieval

1. Check the journal empty rate by route and category.
2. Verify the user has active, embedded journals.
3. Check whether a temporal filter is too narrow.
4. Check `journal_version = journals.version` and the current chunking version.
5. Do not lower the threshold blindly; the P2.2 sweep showed the trade-off.

### Cost burn

1. Check `ai_cost_usd_total` by operation.
2. Confirm budgets in `AI_USER_MONTHLY_BUDGET_USD` and
   `AI_GLOBAL_MONTHLY_BUDGET_USD`.
3. Inspect retry counts and provider errors; retries must not create an
   unbounded cost spike.
4. P3.2 adds the full cost guard and caching policy.

## 8. Simulated failure verification

```powershell
go test ./internal/platform/observability -run 'TestAlertRulesFireOnSimulatedFailures|TestAlertRulesDoNotFireBelowMinimumSamples' -v
go test ./internal/platform/httpx -run 'TestMetricsEndpointAndHTTPMetrics|TestMetricsToken|TestAlertsEndpoint' -v
go test -count=1 -tags=integration -run '^TestMetricsEndpointAndRetrievalMetrics$' ./test/integration -v
```

The first test injects 5xx responses, slow HTTP, slow retrieval, empty
retrieval, provider errors, and slow generation, then asserts that every alert
fires.

Optional Prometheus syntax check:

```powershell
promtool check rules ops/prometheus/alerts.yml
```

## 9. Definition of Done

- [x] Core HTTP, retrieval, generation, provider, token, and cost metrics.
- [x] `/metrics` and alert endpoints.
- [x] Request correlation through `trace_id`.
- [x] SLOs and error budget documented.
- [x] Grafana dashboard and Prometheus alert rules.
- [x] Alerts tested with simulated failures.
- [x] Retrieval and provider failure runbooks.
- [x] No prompt, journal, memory, or conversation content in metrics or logs.

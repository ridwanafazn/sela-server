# SELA Backend Documentation

This directory is the canonical backend documentation set. The mobile
repository keeps read-only snapshots for development; see
`C:\Users\Ridwan\Git-v2\sela-mobile\docs\backend\README.md`.

## Current baseline

| Item | Value |
|---|---|
| API contract | OpenAPI `1.9.0` |
| Database schema | migration `25` |
| Backend Phase 2 | frozen at `v0.2.0` |
| Phase 4A | per-entry journal analysis backend complete |
| Phase 4B | privacy center and unified search backend complete |
| RAG P0–P3 | production-ready engineering gate complete |
| RAG P4 | paused for launch freeze; P4.1 complete, P4.2 partial |
| Verified staging | hosted VPS + Neon + OpenRouter + Ollama + Brevo |
| GCP | deferred until billing and APIs are enabled |

## Source of truth

Use this order when documents disagree:

1. `docs/shared/openapi.yaml` for routes and schemas.
2. `docs/shared/04-database-design.md` and migrations for persistence.
3. `docs/shared/06-api-contract.md` for behavioral API rules.
4. `docs/shared/01-product-specification.md` and
   `docs/shared/10-product-vision-decisions.md` for product scope.
5. `docs/backend/*` for implementation and operations.
6. `HANDOFF.md` for the current session state.
7. `README.md` for the project overview.

## Shared documents

| File | Purpose |
|---|---|
| `shared/01-product-specification.md` | Product scope, modules, functional requirements |
| `shared/02-product-frameworks.md` | Internal reflection frameworks and usage rules |
| `shared/03-system-architecture.md` | Modular monolith and AI pipeline |
| `shared/04-database-design.md` | Tables, constraints, indexes, deferred schema |
| `shared/05-ai-system-design.md` | Prompts, retrieval, memory, insights, privacy |
| `shared/06-api-contract.md` | API behavior, errors, idempotency, phase rules |
| `shared/07-security-and-privacy.md` | Data classes, consent, deletion, logging |
| `shared/08-operations-and-reliability.md` | Environments, jobs, monitoring, backups |
| `shared/09-roadmap.md` | Product and engineering phases |
| `shared/10-product-vision-decisions.md` | Decision record and implementation status |
| `shared/openapi.yaml` | Machine-readable API contract |
| `shared/database-erd.dbml` | Conceptual ERD |

## Backend documents

| File | Status | Purpose |
|---|---|---|
| `backend/01-development-guide.md` | Current | Stack, package layout, workflow |
| `backend/02-backend-implementation.md` | Current | Implementation stages and acceptance |
| `backend/03-ai-integration.md` | Current | Provider adapters, prompts, retrieval, analysis |
| `backend/04-testing-and-deployment.md` | Current | Test strategy, CI, deployment |
| `backend/09-safety-evaluation-cost.md` | Current | Safety gates, evaluation, cost controls |
| `backend/10-phase-2-freeze.md` | Historical | Freeze at schema `16`, OpenAPI `1.3.0` |
| `backend/11-focus-phase.md` | Current | Pre-beta and depth workstreams |
| `backend/12-cloud-run-neon-vertex-setup.md` | Deferred | GCP deployment runbook |
| `backend/13-staging-runbook.md` | Current | Staging status and GCP runbook |
| `backend/14-staging-validation.md` | Historical | Validation at schema `17` |
| `backend/15-staging-without-gcp.md` | Current | Verified local staging path |
| `backend/16-beta-hardening.md` | Current | Health, usage, backup, incidents |
| `backend/17-offline-sync.md` | Current | `GET /journal-changes` contract |
| `backend/18-prepublic.md` | Current | Verification, reset, sessions, export, consent |
| `backend/19-journal-analysis.md` | Current | Per-entry analysis backend |
| `backend/20-phase-4b.md` | Current | Privacy center, unified search, deferred 4B+ |
| `backend/21-rag-architecture-and-assessment.md` | Current | RAG reference architecture, component audit, maturity assessment |
| `backend/22-rag-production-readiness-roadmap.md` | Current | Five-priority, fourteen-phase production-readiness and research roadmap |
| `backend/23-vector-index-decision.md` | Current | P2.1 benchmark and measured decision to defer a global vector index |
| `backend/24-context-precision-and-abstention.md` | Current | P2.2 chunk excerpts, token budget, ablation, gate, and sensitive-journal consent decision |
| `backend/25-memory-query-fusion.md` | Current | P2.3 memory hybrid, temporal queries, query understanding, fusion, prefix, reranker, and long-journal evaluation |
| `backend/26-observability-and-slo.md` | Current | P3.1 metrics, tracing, SLOs, dashboard, alerts, and runbooks |
| `backend/27-reliability-and-cost.md` | Current | P3.2 circuit breaker, retry budget, load test, worker concurrency, cache, and cost controls |
| `backend/28-deployment-readiness.md` | Current | P3.3 parity compose, migration, backup/restore, rollback, secrets/network, scans, incident ownership |
| `backend/29-expert-validation.md` | Current | Blind reviewer packet, human-calibration status, decisions, and analysis plan |
| `backend/30-langchain-assessment.md` | Current | LangChain/LangGraph fit assessment and decision not to adopt in production |
| `backend/31-log-audit.md` | Current | Gate 0 log privacy audit, evidence, test, and residual risks |
| `backend/32-staging-migration-and-backfill.md` | Current | Staging schema `21 → 25`, nomic memory/message backfill, and verification |
| `backend/33-companion-citations.md` | Current | P4.1a journal citations, API shape, privacy, metrics, and limitations |
| `backend/34-companion-feedback.md` | Current | P4.1b feedback API, storage, privacy, export, and limitations |
| `backend/35-conversation-memory.md` | Current | P4.1c rolling summary, message embeddings, privacy, and evaluation |
| `backend/36-long-conversation-quality-evaluation.md` | Current | P4.2 model-level old-fact recall and ablation |
| `backend/37-graph-go-no-go.md` | Current | P4.2 graph diagnostic and no-go decision |
| `backend/38-cross-entry-retrieval-expansion.md` | Current | P4.2 cross-entry addendum, coverage, and synthesis depth 12 |
| `backend/39-launch-readiness.md` | Current | Backend freeze, launch gates, and P4 pause |
| `backend/40-vps-hosting-decision.md` | Current | Cheap VPS shortlist, recommendation, and purchase checklist |
| `backend/41-lightweight-decisions.md` | Current | Lightweight/free-tier decision record and next actions |
| `backend/42-backend-audit.md` | Current | Features, users, ERD, stack, env matrix, validation, and endpoint map |
| `backend/44-tracker.md` | Phase 1 built | Habit tracker: data model, API, export, and the AI plan for phase 3 |

## Sync to the mobile repository

The mobile repository consumes read-only snapshots:

```text
C:\Users\Ridwan\Git-v2\sela-mobile\docs\backend\
```

Run from the mobile repository:

```powershell
.\tool\sync_backend_docs.ps1
```

The script copies the contract, database, AI, security, roadmap, pre-public,
analysis, and Phase 4B documents, then writes `docs/backend/SYNC.md` with the
source commit and current versions. Never edit the mobile snapshots directly.

## Validation

```powershell
go test ./...
go test -tags=integration ./...
go vet ./...
npx --yes @redocly/cli@2.78.0 lint docs/shared/openapi.yaml
```

OpenAPI lint is valid with four pre-existing warnings on the health endpoints.

## Historical documents

`backend/10-phase-2-freeze.md` and `backend/14-staging-validation.md` are
snapshots of their dates. They intentionally keep older versions and must not be
used as the current state. Use `README.md`, `HANDOFF.md`, and the current
documents above.

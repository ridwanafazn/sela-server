# SELA

**A space to understand yourself.**

SELA is an AI-powered journaling and personal reflection companion designed to help people understand their experiences, recognize recurring patterns, connect present situations with past experiences, and make more intentional decisions.

Our philosophy:

> Remember. Understand. Grow.

## Product Principles

1. Personal-first: the user's own journal is the primary source of personal context.
2. Reflection over judgment: SELA helps users understand, not shame themselves.
3. Evidence-aware: insights must be grounded in available context and distinguish facts from hypotheses.
4. User agency: users can inspect, correct, reject, and delete personal memories.
5. Simple experience, intelligent system: the interface stays focused while backend intelligence handles complexity.
6. Privacy by default: personal journal content must be protected throughout its lifecycle.

## Backend Status

Backend Phase 2 is complete and frozen at `v0.2.0`. The pre-public backend and
Phase 4A/4B depth work are complete on the backend.

- API contract: OpenAPI `1.9.0`.
- Hosted staging: `https://api.191.222.34.92.sslip.io/api/v1` on VPSMurah
  (Jakarta, 2 vCPU / 4 GB / 20 GB NVMe, Ubuntu 26.04), with Caddy TLS, Neon,
  OpenRouter, Ollama `nomic-embed-text`, and Brevo SMTP.
- Database schema: migration version `25` (pre-beta, pre-public, Phase 4A,
  Phase 4B, RAG P0, P2.3 memory embeddings, P4.1b message feedback, and P4.1c
  conversation memory).
- Documentation index: `docs/README.md`.
- Release notes: `CHANGELOG.md`.
- Session handoff: `HANDOFF.md`.
- Staging without GCP: `docs/backend/15-staging-without-gcp.md`.
- Beta hardening: `docs/backend/16-beta-hardening.md`.
- Offline sync backend: `docs/backend/17-offline-sync.md`.
- Pre-public backend: `docs/backend/18-prepublic.md`.
- Per-entry journal analysis backend: `docs/backend/19-journal-analysis.md`.
- Privacy center and advanced search: `docs/backend/20-phase-4b.md`.
- RAG architecture and assessment: `docs/backend/21-rag-architecture-and-assessment.md`.
- RAG production-readiness roadmap: `docs/backend/22-rag-production-readiness-roadmap.md`.
- Vector index decision: `docs/backend/23-vector-index-decision.md`.
- Context precision and abstention decision: `docs/backend/24-context-precision-and-abstention.md`.
- Memory, query understanding, and fusion decision: `docs/backend/25-memory-query-fusion.md`.
- Observability and SLOs: `docs/backend/26-observability-and-slo.md`.
- Reliability and cost controls: `docs/backend/27-reliability-and-cost.md`.
- Deployment readiness: `docs/backend/28-deployment-readiness.md`.
- Historical freeze: `docs/backend/10-phase-2-freeze.md`.
- Historical staging validation: `docs/backend/14-staging-validation.md`.
- Active focus phase: `docs/backend/11-focus-phase.md`.

The 2026-11-21 product vision review added a post-freeze MVP scope addendum:

- Weekly and monthly scheduled insights are MVP. The backend schedule API,
  local Docker scheduler, hosted VPS scheduler, and mobile controls/local
  reminders are implemented; hosted metrics and alerts remain pending.
- Per-entry journal analysis is implemented in Phase 4A and in mobile; device
  validation remains pending.
- Sensitive memory requires explicit, revocable consent; the backend consent
  API, retrieval enforcement, and mobile consent UI are implemented.
- Companion v3, insight v3, journal analysis v2, and memory extraction v3
  prompts are active; their live model evaluation is pending.
- Privacy preferences and unified search are implemented in Phase 4B and in
  mobile; device validation remains pending.
- Mobile memory review, insight review, schedule controls, consent UI, privacy
  center, analysis, and editable profile preferences are implemented; partial
  Galaxy A35 validation has passed.

See `docs/shared/10-product-vision-decisions.md`.

GCP deployment, real Vertex embeddings, full Android device sign-off, live model
quality evaluation, and external legal/security gates remain separate
deliverables. The active staging path is the hosted VPS with Neon, OpenRouter,
Ollama, and Brevo; local Docker remains a fallback.

## Repositories

SELA uses two repositories.

### Backend

Repository: `sela-server`

Responsibilities:

- REST API.
- Authentication and authorization.
- Journal and conversation management.
- AI orchestration.
- Memory extraction and retrieval.
- Insight generation.
- Background jobs.
- Database management.
- Deployment and observability.

### Mobile

Repository: `sela-mobile`

Responsibilities:

- Flutter application.
- User onboarding.
- Journal writing experience.
- AI Companion interface.
- Insight presentation.
- Profile and privacy controls.
- Mobile session management.

## Documentation Structure

The backend repository is the canonical source for shared product and technical documentation.

```text
sela-server/
├── docs/
│   ├── shared/
│   │   ├── 01-product-specification.md
│   │   ├── 02-product-frameworks.md
│   │   ├── 03-system-architecture.md
│   │   ├── 04-database-design.md
│   │   ├── 05-ai-system-design.md
│   │   ├── 06-api-contract.md
│   │   ├── 07-security-and-privacy.md
│   │   ├── 08-operations-and-reliability.md
│   │   ├── 09-roadmap.md
│   │   ├── 10-product-vision-decisions.md
│   │   ├── openapi.yaml
│   │   └── database-erd.dbml
│   └── backend/
│       ├── 01-development-guide.md
│       ├── 02-backend-implementation.md
│       ├── 03-ai-integration.md
│       └── 04-testing-and-deployment.md
└── README.md

sela-mobile/
├── docs/
│   └── flutter/
│       ├── 01-development-guide.md
│       ├── 02-ui-ux-specification.md
│       ├── 03-mobile-implementation.md
│       └── 04-testing-and-release.md
└── README.md
```

## Technology Baseline

| Layer | Technology |
|---|---|
| Mobile | Flutter and Dart |
| Backend | Go and Gin |
| Architecture | Modular monolith |
| ORM | GORM |
| Database | Neon PostgreSQL |
| Vector search | pgvector |
| API specification | OpenAPI 3.1 |
| API documentation | Swagger UI or Redoc |
| Container | Docker |
| Container registry | Google Artifact Registry |
| Deployment | Google Cloud Run |
| CI/CD | GitHub Actions |
| Scheduled execution | Cloud Scheduler and Cloud Run Jobs |
| Cache | Provider prompt caching initially |
| Object storage | Cloudflare R2, optional |

## Important Architectural Decisions

- Start with a modular monolith, not microservices.
- PostgreSQL is the source of truth.
- Use SQL migrations. Do not use GORM AutoMigrate in production.
- Use hybrid retrieval: PostgreSQL full-text search and pgvector.
- Keep embedding data derived from original records.
- Abstract LLM and embedding providers behind independent interfaces.
- Do not introduce Redis until actual requirements justify it.
- Do not introduce a separate Python inference service in the initial architecture.
- Use durable database-backed jobs for asynchronous processing.
- Cloud Run services must remain stateless.
- Do not use in-memory timers for scheduled production tasks.
- Use Android-first development when working on Windows. iOS builds require macOS and Xcode.

## Documentation Rules

The words MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY express requirement strength.

- MUST: mandatory requirement.
- SHOULD: recommended unless a documented reason exists.
- MAY: optional implementation.

If implementation conflicts with this documentation, document the reason and update the relevant decision.

## Recommended Reading Order

1. Product specification.
2. Product frameworks.
3. System architecture.
4. Database design.
5. AI system design.
6. API contract.
7. Security and privacy.
8. Operations and reliability.
9. Roadmap.
10. Product vision decisions.
11. Backend or Flutter implementation documents.

## Change Management

Any change affecting the following must be reviewed across both repositories:

- API contracts.
- Database schema.
- Authentication.
- Journal ownership and privacy.
- Memory extraction and retrieval.
- AI response behavior.
- User-facing product modules.

The backend repository owns the canonical shared documentation. The mobile repository should reference the shared contract rather than independently redefining it.

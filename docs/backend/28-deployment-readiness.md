# Deployment and Operational Readiness

Date: 2026-11-23
Status: P3.3 engineering checks complete. Hosted staging dashboard deployment
remains an environment-specific operations step.
Scope: backend `sela-server`.

## 1. Objective

Make the backend deployable, recoverable, supportable, and reviewable without
depending on undocumented local state.

## 2. Staging and production parity

The local staging and container production paths use the same image recipe:

- `Dockerfile` builds `sela-api`, `sela-migrate`, `sela-worker`,
  `sela-scheduler`, `sela-ops`, and `sela-healthcheck`.
- `compose.staging.yml` runs the same image for API, worker, and scheduler.
- The `migrate` service runs `sela-migrate up` once and exits successfully
  before API/worker/scheduler start.
- The API has a `sela-healthcheck` liveness probe.
- All app services use `no-new-privileges`, non-root distroless runtime, and
  bounded JSON log files.
- Environment files are injected at runtime; they are not copied into the
  image.

| Concern | Local staging | Hosted production expectation |
|---|---|---|
| Image | `sela-server:staging-local` | immutable version/tag in registry |
| Database | local PostgreSQL or Neon | Neon pooled URL |
| Migrations | `migrate` service | migration job against direct URL |
| TLS | ngrok/local | platform ingress or reverse proxy |
| Secrets | `.env.staging.local` ignored by Git | secret manager |
| Metrics | `/metrics` with optional token | private scrape network + token |

## 3. Expand-and-contract migration procedure

Migrations are forward-only. Do not rewrite an applied migration.

For a schema-changing release:

1. **Expand**: add nullable columns, new tables, or new indexes. Deploy an
   application version that can run against both old and new shapes.
2. **Dual write/backfill**: write both shapes when necessary; backfill in
   bounded batches with an idempotent worker.
3. **Switch reads**: deploy the application version that reads the new shape.
4. **Observe**: keep the old shape through one deployment window and verify
   metrics, errors, and job health.
5. **Contract**: remove the old column/table in a later release after the
   rollback window.

Rollback rules:

- Prefer rolling back the application image when the schema is backward
  compatible.
- A database down migration is only for a tested local/disposable environment.
- Never run `migrate down` against production unless the release plan explicitly
  says the previous image is compatible and the down migration was exercised.
- The migration job must report `dirty=false`; a dirty migration blocks deploys.

## 4. Backup and restore drill

Executed against a disposable local database with schema `23` (historical drill;
current code is at schema `25`):

```powershell
docker compose up -d postgres
docker exec sela-server-postgres-1 psql -U sela -d sela -c "CREATE DATABASE sela_restore_drill"
$env:DATABASE_URL = "postgres://sela:sela@localhost:5432/sela_restore_drill?sslmode=disable"
$env:DATABASE_URL_UNPOOLED = $env:DATABASE_URL
$env:JWT_ACCESS_SECRET = "restore-drill-secret-0123456789abcdef"
go run ./cmd/migrate up
# create a temporary env file pointing at host.docker.internal
.\scripts\backup-verify.ps1 -EnvFile <temp-env> -OutputDir backups/restore-drill -Port 55433
```

Result:

| Check | Result |
|---|---|
| Dump | `restore-check-20261123-150934.dump`, 0.07 MB |
| Restore target | isolated PostgreSQL 17 + pgvector container |
| Restored schema version | `23` |
| Public tables | `25` |
| Cleanup | restore-check container removed |

The dump and backup directory are ignored by Git.

## 5. Rollback drill

On the same disposable database:

```text
migrate down    -> version=22 dirty=false
migrate version -> version=22 dirty=false
migrate up      -> version=23 dirty=false
migrate version -> version=23 dirty=false
```

This verifies migration down/up mechanics, not a production rollback. Production
rollback still requires the previous application image and a backward-compatible
schema plan.

## 6. Secrets and network review

- `.env`, `.env.*`, and local staging files are ignored by Git.
- `.dockerignore` excludes `.env*`, Git metadata, docs, and local binaries.
- The image runs as `nonroot:nonroot` on distroless.
- `compose.staging.yml` sets `no-new-privileges`.
- `METRICS_TOKEN` can protect metrics; network policy must also restrict
  `/metrics`.
- `DATABASE_URL` must use TLS in hosted environments; the local URL is plaintext
  only for the disposable local database.
- Prompt, journal, memory, and conversation content are not written to metrics
  or usage events.
- Provider API keys are read from environment/secret storage and never logged.

Tracked secret-pattern scan found only deliberate local/test placeholders:

- `.env.example` local database URL and `oc_sk_...` placeholder;
- CI/local test database URLs;
- integration-test fixtures and backup drill defaults.

No production credential or private key was found in tracked files.

## 7. Dependency and security scanning

Executed:

```powershell
go vet ./...
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
```

Result:

- `go vet`: clean.
- `govulncheck`: **0 reachable vulnerabilities** in the code; 3 vulnerabilities
  exist in required modules but are not called by this code.
- `docker build -t sela-server:staging-local .`: success (distroless image with
  all six binaries).
- `docker compose -f compose.staging.yml config --quiet`: success.

Race detector note: `go test -race ./...` is not available in the current
Windows shell because the CGO toolchain is not configured. Run it in CI/Linux or
on the build host before a public release.

## 8. Incident runbook and ownership

### Ownership

| Role | Owner |
|---|---|
| Primary backend on-call | Backend owner (Ridwan) |
| Provider escalation | Provider support/status page |
| Security/privacy escalation | Project owner + external counsel as needed |
| Public communication | Project owner |

There is no 24/7 rotation before public beta. Until then, alerts are reviewed
during active development/staging windows. A formal rotation, paging policy, and
post-incident review process are required before public launch.

### Severity

- **Sev1**: cross-user data exposure, total API/DB outage, destructive data loss.
  Stop writes, preserve evidence, notify owner, follow the privacy incident path.
- **Sev2**: provider outage causing broad 5xx/latency, migration failure,
  retrieval empty rate sustained above target. Degrade gracefully and update
  status.
- **Sev3**: single-feature errors, cost spike, isolated job failures.

### First response

1. Check `/api/v1/health/ready`, `/metrics`, and
   `/api/v1/metrics/alerts`.
2. Identify the affected `trace_id`.
3. Run `sela-ops health -json` for migration, job, usage, and stale-memory
   checks.
4. Check provider status and recent deployments.
5. Roll back the image if the incident started with a release and the schema is
   compatible.
6. Record timeline, impact, mitigation, and follow-up owner.

Use `docs/backend/26-observability-and-slo.md` for retrieval/provider failure
runbooks and `docs/backend/27-reliability-and-cost.md` for circuit/retry/cost
details.

## 9. Hosted staging dashboard

The dashboard and alert artifacts are versioned in `ops/`. Hosted staging
deployment still requires environment access:

- deploy Prometheus with `ops/prometheus/prometheus.yml` and `alerts.yml`;
- import `ops/grafana/sela-observability.json`;
- configure the `METRICS_TOKEN` scrape header if enabled;
- verify the dashboard shows HTTP, retrieval, generation, provider, and cost
  panels.

This is an external environment step, not a code gap. Do not mark public beta
ready until the hosted dashboard and alerts are verified.

## 10. Final readiness checklist

- [x] Same Docker image used for API/worker/scheduler/migrate.
- [x] Migration job runs before app services.
- [x] API healthcheck binary exists.
- [x] Backup/restore drill passed.
- [x] Migration down/up rollback drill passed.
- [x] Secret scan and dependency scan performed.
- [x] Non-root container and no-new-privileges configured.
- [x] Metrics token/network guidance documented.
- [x] Incident ownership and severity documented.
- [ ] Hosted staging dashboard deployed and verified.
- [ ] Race detector run on a CGO-enabled CI runner.
- [ ] External legal/privacy/security review completed.
- [ ] Backup retention and off-site restore tested in the hosted environment.

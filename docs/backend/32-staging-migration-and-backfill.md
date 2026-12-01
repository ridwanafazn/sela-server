# Staging Migration and Memory Backfill

Date: 2026-12-01
Status: Migration `21 → 25` complete. Memory backfill complete.
Scope: Neon staging (`sela` project) + local Ollama embeddings.

## 1. Result summary

| Check | Result |
|---|---|
| Migration before | `version=21 dirty=false` |
| Migration after | `version=25 dirty=false` |
| Migration duration | ~2 seconds |
| Eligible memories | 87 active/candidate |
| Memory embeddings before | 0 |
| Memory embeddings after | 87 |
| Embedding model | `nomic-embed-text` |
| Vector dimensions | 768 for all 87 |
| Missing or stale vectors | 0 |
| Pending/retry jobs | 0 |
| Failed memory jobs in the last 2h | 0 |
| Staging health | Migration OK, jobs OK; one scheduler warning remains |

## 2. Migration

Executed against the direct Neon URL from `.env.staging`:

```text
go run ./cmd/migrate version   -> version=21 dirty=false
go run ./cmd/migrate up        -> version=25 dirty=false
```

The `migrate up` run applied migrations `22` (embedding versions), `23`
(memory embeddings), `24` (Companion message feedback), and `25`
(conversation summaries and message embeddings). Migrations `24` and `25` are
schema-only and require no memory backfill; message embeddings are backfilled
separately.

Do not run `migrate down` against staging as a routine operation. A local
disposable rollback drill already exists in
`docs/backend/28-deployment-readiness.md`.

## 3. Embedding model discovery

The staging database is not using Vertex embeddings:

| Table | Model | Count |
|---|---|---:|
| `journal_embeddings` | `nomic-embed-text` | 23 |
| `memory_embeddings` before | — | 0 |

`.env.staging` describes Vertex/Gemini for a Cloud Run-style environment, but
the actual staging data was built with local **nomic-embed-text**. Using Vertex
would create a second, incompatible embedding space and memory retrieval would
not see the existing journal vectors.

### Failed first attempt

The first backfill used `.env.staging` as-is:

- 87 memory embedding jobs were enqueued with `gemini-embedding-001`;
- processing failed with `403 BILLING_DISABLED` from Vertex AI;
- the 87 failed jobs were removed so they would not pollute staging health;
- the Vertex AI API, which had been temporarily enabled for diagnosis, was
  disabled again. Billing remains disabled.

No Vertex embeddings were written.

## 4. Successful backfill

The corrected run used:

- Neon database URLs from `.env.staging`;
- embedding overrides from `.env.staging.local`;
- `EMBEDDING_PROVIDER=openai`;
- `EMBEDDING_BASE_URL=http://localhost:11434/v1`;
- `EMBEDDING_MODEL=nomic-embed-text`;
- `EMBEDDING_DIMENSION=768`;
- local Ollama with `nomic-embed-text:latest`.

Commands, with credentials supplied through environment variables and not
echoed:

```text
go run ./cmd/worker -backfill-memory
  -> 87 memory embedding jobs enqueued for nomic-embed-text

go run ./cmd/worker -once
  -> 87 memory.embedding jobs completed
  -> 87 memory embeddings stored
  -> elapsed ~47 seconds
```

After P4.1c, the same environment was used to backfill existing conversation
messages:

```text
go run ./cmd/worker -backfill-messages
  -> 10 message embedding jobs enqueued

go run ./cmd/worker -once
  -> 10 message.embedding jobs completed
  -> 10 message embeddings stored
  -> elapsed ~6 seconds
```

## 5. Verification

SQL checks:

| Check | Result |
|---|---:|
| `memory_embeddings` grouped by model | `nomic-embed-text`: 87 |
| `vector_dims(embedding)` | 768: 87 |
| Current memory vectors (`content_hash = md5(content)`) | 87 |
| Missing or stale memory vectors | 0 |
| `scheduled_jobs` memory.embedding status | completed: 87 |
| `message_embeddings` | `nomic-embed-text`: 10, 768 dimensions |
| `scheduled_jobs` message.embedding status | completed: 10 |
| Conversation summaries | 0 (no conversation has reached 30 messages) |
| Pending/retry jobs | 0 |
| Recent failed jobs | 0 |

Health snapshot:

```json
{
  "status": "fail",
  "migration_version": 25,
  "migration_expected": 25,
  "migration_dirty": false,
  "pending_jobs": 0,
  "failed_jobs_24h": 0,
  "oldest_pending_minutes": 0,
  "due_schedules": 1,
  "ai_calls_24h": 0,
  "ai_failures_24h": 0,
  "problems": [
    "scheduled insights are due; scheduler is behind"
  ]
}
```

The only health problem is the scheduler backlog (`due_schedules=1`), not
migration or memory backfill. It is a separate operational follow-up.

## 6. Files and configuration

- Migration files: `migrations/000022_embedding_versions.up.sql`,
  `migrations/000023_memory_embeddings.up.sql`,
  `migrations/000024_message_feedback.up.sql`,
  `migrations/000025_conversation_memory.up.sql`
- Backfill code: `cmd/worker/main.go` (`runMemoryBackfill`)
- Memory embedding repository:
  `internal/modules/memory/repository.go`
- Staging runbook: `docs/backend/13-staging-runbook.md`
- Deployment/backup record: `docs/backend/28-deployment-readiness.md`

Environment files remain gitignored. No credential is recorded in this
document.

## 7. Follow-ups

1. Run `sela-worker -schedules` when the staging scheduler window is open, then
   process or explicitly defer the due insight jobs.
2. Resolve the configuration split: staging data uses `nomic-embed-text`, while
   `.env.staging` describes Vertex. For local/staging runs against this Neon
   database, use the local Ollama override documented above. For a future
   Cloud Run deployment, either migrate embeddings to Vertex or configure the
   Cloud Run job to use an accessible nomic endpoint consistently.
3. Re-run the memory retrieval smoke test/evaluation after scheduler work.
4. Do not enable Vertex billing just for backfill; it is not required when the
   staging embedding model is nomic.

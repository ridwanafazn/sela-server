# Conversation Memory (P4.1c)

Date: 2026-12-01
Status: Engineering complete. Long-conversation coverage evaluated. Model-level
old-fact recall is evaluated separately in P4.2; see
`docs/backend/36-long-conversation-quality-evaluation.md`.
Scope: backend `sela-server`.

## 1. Objective

Keep long Companion conversations coherent without sending every old message to
the provider. The implementation adds:

- a rolling conversation summary;
- message embeddings for semantic recall of older messages;
- a bounded conversation-context block in the system prompt.

## 2. Architecture

```text
messages ──► rolling summary job ──► conversation_summaries (latest wins)
    │
    └────────► message embedding job ──► message_embeddings
                                              │
current question ──► query embedding ──► recall older messages
                                              │
                         summary + recalled messages
                                              │
                                      bounded system block
```

### Rolling summary

- Triggered after a conversation reaches 30 messages.
- The latest 20 messages stay as verbatim recent history.
- At least 10 new older messages are summarized per run.
- A previous summary is included as input, so the summary rolls forward.
- Versioned by `conversation_summary/v1`.
- Maximum summary length: 250 words / 3,000 characters stored.

### Message embeddings

- Every regular user and assistant message is embedded asynchronously.
- Model: the configured embedding model (`nomic-embed-text` in staging).
- 768 dimensions.
- One vector per message and model, keyed by content hash.
- Recall returns up to four older messages at cosine similarity ≥ 0.25.
- The most recent 20 messages are excluded from recall to preserve recency.

### Prompt budget

- Recent history remains 1,500 tokens.
- Conversation context block is capped at 900 tokens.
- Summary is capped at 550 tokens inside the block.
- Each recalled message is capped at 220 tokens.

## 3. Storage

Migration `25` creates:

### `conversation_summaries`

- id, conversation_id, user_id;
- summary;
- through_message_id, through_created_at;
- message_count;
- prompt_version, model;
- created_at.

Append-only versions; the newest row is active.

### `message_embeddings`

- id, user_id, conversation_id, message_id;
- embedding_model, content_hash;
- embedding `vector(768)`;
- created_at;
- unique `(message_id, embedding_model)`.

Both tables cascade on conversation/message/user deletion.

## 4. Jobs

- `conversation.summary` — summarizes old messages and rolls the summary.
- `message.embedding` — embeds one message.
- Message embedding jobs are enqueued in the same transaction as the assistant
  reply.
- Summary jobs are enqueued after the reply when the conversation has at least
  30 messages. The worker no-ops until enough new old messages exist.
- `sela-worker -backfill-messages` enqueues embeddings for existing messages.
- Staging backfill: 10/10 messages embedded with `nomic-embed-text` (768d).

## 5. API and metadata

No new public endpoint is required. Assistant message metadata now includes:

- `conversation_summary_used`;
- `recalled_messages`.

The summary itself is not returned to the client; it is internal context.

## 6. Privacy

- Conversation content is always available in the active conversation; the
  summary and recalled messages are not gated by memory consent.
- `ai_context_mode` still controls journal/memory retrieval; it does not remove
  the active conversation.
- Summary and embedding rows are derived data; account export includes
  summaries. Embeddings are not exported.
- Logs contain IDs, counts, model names, and latency only. No message or summary
  content is logged.
- Deleting a conversation/user cascades summaries and embeddings.

## 7. Evaluation

Engineering evaluation:

- 30 synthetic conversation messages;
- a salient old fact in the first 10 messages;
- recent-20 baseline cannot include the old fact;
- summary covers the first 10 messages;
- message embedding recall returns the exact old message as the top match.

Deterministic result:

| Check | Result |
|---|---:|
| Summary created after 30 messages | 1 |
| Messages covered by first summary | 10 |
| Message embeddings stored | 30/30 |
| Old-fact coverage with recent-only history | 0/1 |
| Old-fact coverage with summary/recall block | 1/1 |
| Exact-match old message recalled | top-1 |

Report: `test/eval/reports/conversation-memory.md`.

This is a coverage/plumbing evaluation, not proof of model-level answer quality.

Model-level old-fact recall is measured in P4.2 with 8 synthetic conversations
and 16 probes. The two-arm run scored recent-only `0/16` versus summary/recall
`15/16`. The four-arm ablation scored summary-only `15/16`, recall-only `14/16`,
and summary/recall `16/16`, with summary coverage `16/16` and recall coverage
`14/16`. Both components carry signal; combined is the only arm with zero
observed misses and zero hallucination. Summary-only's single miss is a candidate
judge false negative, and recall-only's two misses are retrieval misses. The
sample is small, stochastic, and self-judged, so the component ordering is
directional. The harness and method are documented in
`docs/backend/36-long-conversation-quality-evaluation.md`.

## 8. Limitations

- Summary generation is asynchronous; the first reply after crossing the
  threshold may not have the summary yet.
- A summary can omit nuance or a low-salience detail.
- Recall threshold and limit are engineering defaults, not tuned on real data.
- Staging has no long conversation yet, so `conversation_summaries` is empty
  there; the integration test covers the path.
- Model-level long-conversation quality is measured only on a small synthetic
  set; it is not human-reviewed and does not cover long-horizon synthesis or
  emotional continuity.

## 9. Verification

Executed on 2026-12-01:

```powershell
go test ./...
go vet ./...
go test -count=1 -tags=integration ./test/integration
```

Key test: `TestConversationSummaryAndMessageEmbeddings`.

Staging:

- schema `25`;
- 10/10 messages embedded with `nomic-embed-text` (768 dimensions);
- 0 summaries because no conversation has reached 30 messages yet;
- 0 pending jobs.

## 10. Implementation

- `migrations/000025_conversation_memory.up.sql`
- `prompts/conversation_summary/v1.md`
- `prompts/embed.go`
- `internal/modules/conversation/summary.go`
- `internal/modules/conversation/embedding.go`
- `internal/modules/conversation/prompt.go`
- `internal/modules/conversation/service.go`
- `internal/modules/conversation/repository.go`
- `internal/modules/job/model.go`
- `internal/modules/job/queue.go`
- `cmd/worker/main.go`
- `internal/app/app.go`
- `test/integration/conversation_memory_test.go`
- `docs/backend/35-conversation-memory.md`

## 11. Next

P4.1 is complete at the engineering level. P4.2 added the model-level
long-conversation evaluation and the four-arm summary/recall ablation; see
`docs/backend/36-long-conversation-quality-evaluation.md`. The next experiment
is the graph go/no-go diagnostic on cross-entry failures. The external beta
gates remain separate.

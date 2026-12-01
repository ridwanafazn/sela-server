# Conversation Memory Evaluation

Generated: 2026-12-01
Type: deterministic plumbing/coverage evaluation
Implementation: P4.1c rolling summary + message embeddings

## Scenario

- 30 synthetic messages in one conversation.
- The first 10 messages contain a salient old fact.
- The recent-message window is 20, so the old fact is outside a recent-only
  prompt.
- P4.1c summarizes the first 10 messages and embeds all 30 messages.

## Result

| Check | Result |
|---|---:|
| Summary created after 30 messages | 1 |
| Messages covered by first summary | 10 |
| Message embeddings stored | 30/30 |
| Old-fact coverage with recent-only history | 0/1 |
| Old-fact coverage with summary/recall block | 1/1 |
| Exact-match old message recalled | top-1 |
| Pending/failed jobs after processing | 0 |

## Interpretation

The implementation closes the mechanical gap: an old fact that would be lost
by a recent-only window is present in the summarized/recalled context.

This does **not** prove that a real model will use the context correctly. A
model-level long-conversation generation evaluation is still required before
claiming answer-quality improvement.

## Test

`TestConversationSummaryAndMessageEmbeddings` in
`test/integration/conversation_memory_test.go`.

## Staging snapshot

- schema `25`;
- 10/10 existing messages embedded with `nomic-embed-text` (768d);
- no conversation has 30 messages yet, so no staging summary exists;
- 0 pending jobs.

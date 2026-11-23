# Ambiguous Follow-Up Ablation

Generated: 2026-11-23T03:02:52Z

- Embedding provider: `ollama`
- Embedding model: `nomic-embed-text`
- Cases: 5

| Arm | Recall@8 |
|---|---:|
| Ambiguous query alone | 0.267 |
| Resolved with previous user message | 1.000 |

Resolution prepends the previous user message only when the query is short or pronoun-heavy. It is deterministic and does not use an LLM.

# Long-Journal Evaluation

Generated: 2026-11-23T03:02:43Z

- Embedding provider: `ollama`
- Embedding model: `nomic-embed-text`
- Long journals: 6 x ~10,000 characters
- Queries: 6, each targeting a late marker from one journal

| Metric | Value |
|---|---:|
| Recall@8 | 1.000 |
| MRR | 1.000 |
| Chunk prompt late-marker coverage | 4/6 |
| Whole-journal prompt late-marker coverage | 1/6 |

Chunk retrieval selects the best chunk per journal before the candidate limit. The prompt coverage check then applies the same 4,000-token budget used by Companion. Whole-journal context spends the budget on early sources; chunk context retains late passages.

Generation-quality effect remains unmeasured; this report covers retrieval and context assembly only.

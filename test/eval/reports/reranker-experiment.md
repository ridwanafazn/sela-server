# Reranker Experiment

Generated: 2026-11-23T03:04:05Z

- Provider: `openai-compatible`
- Model: `deepseek-v4.1-flash`
- Queries: 10
- Reranker errors: 3
- Average reranker latency: 5.657s

| Arm | Recall@5 | Recall@8 | MRR@10 | nDCG@8 |
|---|---:|---:|---:|---:|
| Weighted retrieval | 1.000 | 1.000 | 0.950 | 0.963 |
| LLM reranker | 1.000 | 1.000 | 0.933 | 0.950 |

## Decision

Reject for now: no material nDCG@8 gain or latency exceeds the 1.5s budget. Keep the weighted retrieval path.

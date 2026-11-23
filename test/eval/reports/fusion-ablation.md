# Fusion Ablation

Generated: 2026-11-23T03:23:11Z

- Embedding provider: `ollama`
- Embedding model: `nomic-embed-text`
- Dataset: v1 (100 queries)

| Fusion | Recall@5 | Recall@8 | MRR@10 | nDCG@8 | Context P@8 | Context R@8 | p95 latency |
|---|---:|---:|---:|---:|---:|---:|---:|
| weighted | 0.794 | 0.832 | 0.733 | 0.738 | 0.213 | 0.832 | 67ms |
| rrf | 0.832 | 0.883 | 0.703 | 0.735 | 0.221 | 0.883 | 79ms |

RRF uses `1 / (60 + rank)` over the full-text and vector channels. Weighted fusion uses the production score.

Final decision: **keep weighted**.

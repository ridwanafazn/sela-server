# Embedding Prefix Ablation

Generated: 2026-11-23T03:22:34Z

- Embedding model: `nomic-embed-text`
- Dataset: v1 (100 queries)

| Arm | Recall@5 | Recall@8 | MRR@10 | nDCG@8 | Context P@8 | Context R@8 |
|---|---:|---:|---:|---:|---:|---:|
| raw | 0.794 | 0.832 | 0.733 | 0.738 | 0.213 | 0.832 |
| nomic task prefixes | 0.800 | 0.814 | 0.728 | 0.727 | 0.209 | 0.814 |

Task prefixes require a full re-embed when adopted. They are accepted only when the gain is material and consistent.

Final decision: **reject**.

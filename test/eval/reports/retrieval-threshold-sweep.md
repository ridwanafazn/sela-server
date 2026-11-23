# Retrieval Threshold Sweep

Generated: 2026-11-23T03:05:14Z

- Embedding provider: `ollama`
- Embedding model: `nomic-embed-text`
- Dataset: v1 (100 queries, 8 unanswerable)
- Observation depth: top 20 candidates per query

## Score separation

| Signal | Answerable p50 | Unanswerable p50 |
|---|---:|---:|
| Hybrid score | 0.711 | 0.377 |
| Vector similarity | 0.632 | 0.567 |

- Maximum top vector similarity for answerable queries: `0.823`
- Minimum top vector similarity for unanswerable queries: `0.401`

A useful gate needs the unanswerable distribution to sit below the answerable distribution. Overlap means no single global threshold can separate them.

## Hybrid score gate

| Min score | Recall@8 | Answerable empty rate | Unanswerable FP |
|---:|---:|---:|---:|
| 0.25 | 0.832 | 0.000 | 1.000 |
| 0.30 | 0.832 | 0.000 | 1.000 |
| 0.35 | 0.822 | 0.011 | 0.500 |
| 0.40 | 0.782 | 0.043 | 0.500 |
| 0.45 | 0.739 | 0.076 | 0.375 |
| 0.50 | 0.701 | 0.076 | 0.375 |
| 0.55 | 0.670 | 0.076 | 0.375 |

The hybrid score includes lexical overlap and recency, so it is inflated even when the query has no real answer.

## Vector similarity gate

| Min score | Recall@8 | Answerable empty rate | Unanswerable FP |
|---:|---:|---:|---:|
| 0.20 | 0.816 | 0.000 | 1.000 |
| 0.25 | 0.816 | 0.000 | 1.000 |
| 0.30 | 0.816 | 0.000 | 1.000 |
| 0.35 | 0.794 | 0.000 | 1.000 |
| 0.40 | 0.753 | 0.000 | 1.000 |
| 0.45 | 0.752 | 0.033 | 1.000 |
| 0.50 | 0.692 | 0.109 | 0.750 |
| 0.55 | 0.596 | 0.152 | 0.500 |
| 0.60 | 0.514 | 0.239 | 0.500 |
| 0.65 | 0.353 | 0.424 | 0.500 |
| 0.70 | 0.188 | 0.620 | 0.250 |

Text-only candidates have vector score 0 and are dropped while the gate is active.

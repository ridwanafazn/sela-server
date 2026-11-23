# Retrieval Threshold Sweep

Generated: 2026-11-23T00:32:22Z

- Embedding provider: `ollama`
- Embedding model: `nomic-embed-text`
- Dataset: v1 (100 queries, 8 unanswerable)
- Observation depth: top 20 candidates per query

## Score separation

| Signal | Answerable p50 | Unanswerable p50 |
|---|---:|---:|
| Hybrid score | 0.731 | 0.377 |
| Vector similarity | 0.640 | 0.567 |

- Maximum top vector similarity for answerable queries: `0.823`
- Minimum top vector similarity for unanswerable queries: `0.401`

A useful gate needs the unanswerable distribution to sit below the answerable distribution. Overlap means no single global threshold can separate them.

## Hybrid score gate

| Min score | Recall@8 | Answerable empty rate | Unanswerable FP |
|---:|---:|---:|---:|
| 0.25 | 0.687 | 0.000 | 1.000 |
| 0.30 | 0.681 | 0.000 | 1.000 |
| 0.35 | 0.656 | 0.076 | 0.500 |
| 0.40 | 0.594 | 0.163 | 0.500 |
| 0.45 | 0.546 | 0.207 | 0.375 |
| 0.50 | 0.535 | 0.207 | 0.375 |
| 0.55 | 0.505 | 0.217 | 0.375 |

The hybrid score includes lexical overlap and recency, so it is inflated even when the query has no real answer.

## Vector similarity gate

| Min score | Recall@8 | Answerable empty rate | Unanswerable FP |
|---:|---:|---:|---:|
| 0.20 | 0.687 | 0.000 | 1.000 |
| 0.25 | 0.687 | 0.000 | 1.000 |
| 0.30 | 0.687 | 0.000 | 1.000 |
| 0.35 | 0.687 | 0.000 | 1.000 |
| 0.40 | 0.687 | 0.000 | 1.000 |
| 0.45 | 0.687 | 0.011 | 1.000 |
| 0.50 | 0.641 | 0.043 | 0.750 |
| 0.55 | 0.563 | 0.141 | 0.500 |
| 0.60 | 0.509 | 0.228 | 0.500 |
| 0.65 | 0.353 | 0.391 | 0.500 |
| 0.70 | 0.188 | 0.620 | 0.250 |

Text-only candidates have vector score 0 and are dropped while the gate is active.

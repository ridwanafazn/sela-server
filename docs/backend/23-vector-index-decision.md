# Vector Index Decision

Date: 2026-11-22
Status: P2.1 complete. Decision: no global vector index yet.

## 1. Question

Should SELA add a global pgvector HNSW or IVFFlat index on
`journal_embeddings.embedding`?

The query path always filters by:

- `user_id`,
- `embedding_model`,
- `journal_version`,
- `chunking_version`,
- active journal and deletion state.

The question is therefore not "which vector index is fastest in isolation?" but
"which index is fastest after the per-user filter is applied?"

## 2. Benchmark setup

Harness: `test/eval/vector_index_integration_test.go`.

| Item | Value |
|---|---:|
| Heavy user chunks | 5,000 |
| Light users | 100 x 50 chunks |
| Total chunks | 10,000 |
| Dimension | 768 |
| Heavy queries | 20 |
| Light queries | 10 |
| Exact ground truth | top-10 cosine neighbors computed from seeded vectors |

The heavy user represents 50% of the synthetic corpus. This is deliberately a
stress case: if a global vector index cannot win when the per-user filter is
broad, it is unlikely to win when the filter is more selective.

Command:

```powershell
docker compose up -d postgres
$env:VECTOR_BENCH = "1"
go test -count=1 -tags=integration -run '^TestVectorIndexBenchmark$' ./test/eval -v -timeout 30m
```

Report: `test/eval/reports/vector-index-benchmark.md`.

## 3. Results

| Index | p50 | p95 | Recall@10 | Index size | Build time |
|---|---:|---:|---:|---:|---:|
| Baseline (B-tree filter + sort) | **39.59 ms** | 54.36 ms | 1.000 | - | - |
| Baseline + `work_mem=64MB` | 40.34 ms | 56.56 ms | 1.000 | - | - |
| HNSW (`m=16`, `ef_construction=64`, `ef_search=40`) | 43.47 ms | 52.56 ms | 1.000 | 21 MB | 9.59 s |
| HNSW + `iterative_scan` + `ef_search=100` | 40.15 ms | 56.87 ms | 1.000 | 21 MB | 10.46 s |
| IVFFlat (`lists=100`, `probes=10`) | 40.70 ms | **49.93 ms** | 1.000 | 40 MB | 1.36 s |
| IVFFlat (`lists=100`, `probes=20`) | 42.20 ms | 65.45 ms | 1.000 | 40 MB | 1.33 s |

## 4. Decision

**No global HNSW or IVFFlat index is added.**

Reasons:

1. The existing B-tree filter plus sort has the best p50 latency.
2. HNSW improves p95 slightly but worsens p50 and requires a 21 MB index and a
   10-second build on only 10,000 chunks.
3. IVFFlat improves p95 by about 8% but worsens p50 and uses a 40 MB index.
4. All methods already have Recall@10 `1.000`; recall is not the current
   problem.
5. A global vector index is filtered after the index scan. With more users and
   more selective per-user filters, that behavior can become worse, not better.
6. A 40 ms p50 at this scale is acceptable for the beta. The bottleneck is
   answer quality and context quality, not vector search latency.

This is a measured decision, not a missing feature.

## 5. What remains

Revisit the decision when one of these is true:

- a user regularly has more than 50,000 chunks,
- total chunks exceed 1,000,000,
- p95 per-user retrieval exceeds the agreed latency target,
- a partition-aware benchmark shows a clear win.

The next index experiment should test **per-user pruning** strategies, such as
hash partitioning on `user_id` or a dedicated vector store, rather than a global
HNSW index filtered after the scan.

## 6. Reproducibility

- Harness: `test/eval/vector_index_integration_test.go`
- Report: `test/eval/reports/vector-index-benchmark.md`
- Dataset size can be overridden:
  - `VECTOR_BENCH_HEAVY_CHUNKS`
  - `VECTOR_BENCH_LIGHT_USERS`
  - `VECTOR_BENCH_LIGHT_CHUNKS`
  - `VECTOR_BENCH_HEAVY_QUERIES`
  - `VECTOR_BENCH_LIGHT_QUERIES`

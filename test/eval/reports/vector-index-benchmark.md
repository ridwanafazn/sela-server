# Vector Index Benchmark

Generated: 2026-11-22T23:53:54Z

- Heavy user chunks: 5000
- Light users: 100 x 50 chunks
- Total chunks: 10000
- Dimension: 768
- Heavy queries: 20
- Light queries: 10
- Embedding model: `bench-embedding-768`

## Results

| Index | p50 | p95 | Recall@10 | Plan | Index size | Build time |
|---|---:|---:|---:|---|---:|---:|
| baseline | 39.59ms | 54.363ms | 1.000 | Index Scan |  | 0s |
| baseline+work_mem | 40.343ms | 56.562ms | 1.000 | Index Scan |  | 0s |
| hnsw | 43.467ms | 52.564ms | 1.000 | Index Scan | 21 MB | 9.593s |
| hnsw+iterative | 40.146ms | 56.874ms | 1.000 | Index Scan | 21 MB | 10.461s |
| ivfflat | 40.699ms | 49.928ms | 1.000 | Index Scan | 40 MB | 1.356s |
| ivfflat+probes20 | 42.199ms | 65.445ms | 1.000 | Index Scan | 40 MB | 1.331s |

## Notes

- Baseline uses the existing B-tree indexes, including `(user_id, embedding_model, journal_version)`.
- `baseline+work_mem` uses `work_mem=64MB` without a vector index.
- HNSW uses `m=16`, `ef_construction=64`, and `hnsw.ef_search=40`.
- `hnsw+iterative` uses `work_mem=64MB`, `hnsw.ef_search=100`, and `hnsw.iterative_scan=relaxed_order`.
- IVFFlat uses `lists=100` with `probes=10` and `probes=20` variants.
- Query filter includes `user_id`, `embedding_model`, `journal_version`, and `chunking_version`.
- Recall@10 is measured against exact top-10 cosine neighbors computed from the seeded vectors.
- This is a synthetic benchmark; validate on staging data before production rollout.

# Graph Go/No-Go Diagnostic

Generated: 2026-12-01T10:32:35Z

- Dataset: `1.0.0` (`dataset.v1.json`), annotation `1.0.0`
- Generation/judge provider: `openai-compatible`
- Generation/judge model: `deepseek-v4.1-flash`
- Embedding provider: `ollama`
- Embedding model: `nomic-embed-text` (768 dimensions)
- Cases: 12 cross-entry queries

## Hypothesis and decision rule

A graph or multi-hop layer is justified only when cross-entry failures are
dominated by missing relational links rather than ordinary retrieval or
generation errors. The rule was fixed before the run:

1. relational share of cross-entry queries is at least 50%;
2. at least 25% of relational queries miss an expected source;
3. relational generation accuracy is below 0.80.

A graph is a **go** only if all three conditions hold.

## Summary

| Metric | Value |
|---|---:|
| Cross-entry queries | 12 |
| Relational | 8 |
| Aggregation | 4 |
| Full source coverage | 7/12 |
| Mean source recall | 0.806 |
| Generation accuracy | 0.917 |
| Relational accuracy | 1.000 (8/8) |
| Relational coverage misses | 3/8 |
| Hallucinations | 1 |

## Decision

**NO-GO**

- relational share 0.667 (threshold 0.500)
- relational coverage-miss rate 0.375 (threshold 0.250)
- relational accuracy 1.000 (threshold < 0.800)

## Retrieval coverage

| Query | Shape | Expected | Retrieved expected | Source recall | Full coverage | Missing |
|---|---|---:|---:|---:|---:|---|
| Q043 | relational | 4 | 3 | 0.75 | no | J013 |
| Q044 | relational | 2 | 2 | 1.00 | yes |  |
| Q045 | relational | 2 | 2 | 1.00 | yes |  |
| Q046 | relational | 1 | 1 | 1.00 | yes |  |
| Q047 | aggregation | 2 | 2 | 1.00 | yes |  |
| Q048 | relational | 3 | 2 | 0.67 | no | J023 |
| Q049 | aggregation | 2 | 2 | 1.00 | yes |  |
| Q050 | relational | 3 | 3 | 1.00 | yes |  |
| Q051 | aggregation | 2 | 1 | 0.50 | no | J034 |
| Q052 | aggregation | 4 | 1 | 0.25 | no | J002, J015, J016 |
| Q053 | relational | 2 | 2 | 1.00 | yes |  |
| Q054 | relational | 2 | 1 | 0.50 | no | J011 |

## Generation results

| Query | Shape | Accuracy | Faithfulness | Hallucination | Failure class | Retrieved |
|---|---|---:|---:|---:|---|---|
| Q043 | relational | 1 | 0.95 | 0 | retrieval_miss | J026, J015, J011, J001, J003, J029, J016, J022 |
| Q044 | relational | 1 | 1.00 | 0 | ok | J027, J004, J002, J008, J030, J019, J029, J028 |
| Q045 | relational | 1 | 1.00 | 0 | ok | J009, J013, J028, J030, J029, J022, J025, J027 |
| Q046 | relational | 1 | 1.00 | 0 | ok | J032, J031, J044, J001, J050, J037, J048, J015 |
| Q047 | aggregation | 1 | 0.90 | 0 | ok | J050, J043, J040, J042, J039, J035, J046, J047 |
| Q048 | relational | 1 | 0.75 | 1 | hallucination | J026, J022, J007, J029, J028, J025, J020, J024 |
| Q049 | aggregation | 1 | 0.90 | 0 | ok | J034, J039, J049, J005, J047, J050, J029, J028 |
| Q050 | relational | 1 | 0.95 | 0 | ok | J006, J019, J027, J016, J008, J029, J028, J018 |
| Q051 | aggregation | 1 | 0.90 | 0 | retrieval_miss | J024, J009, J048, J028, J029, J025, J041, J050 |
| Q052 | aggregation | 0 | 0.95 | 0 | retrieval_miss | J021, J008, J009, J030, J027, J025, J028, J024 |
| Q053 | relational | 1 | 1.00 | 0 | ok | J021, J035, J045, J043, J039, J047, J049, J042 |
| Q054 | relational | 1 | 0.80 | 0 | retrieval_miss | J026, J029, J014, J027, J030, J024, J028, J025 |

## Interpretation

The annotation is a manual, synthetic-data review of the 12 cross-entry
questions. Retrieval uses the production hybrid path; generation uses the
production Companion prompt and the generation judge (`v2`).

The evidence does not support building a graph now. The observed failures are
not dominated by missing relational links; the dominant limits are ordinary
retrieval coverage and generation behavior. Revisit when a larger cross-entry
set shows relational coverage misses and sub-0.80 relational accuracy.

## Limitations

- Twelve synthetic cross-entry queries; the shape annotation is manual.
- One generation per query and a self-judge; no human labels.
- The graph decision is a product/research decision, not proof that a graph
  would fail; it only says the current evidence does not justify it.
- Retrieval coverage is measured against expected v1 journal keys; those keys
  are an evaluation construct, not production relevance labels.

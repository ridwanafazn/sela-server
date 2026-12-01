# Cross-Entry Coverage Report

Generated: 2026-12-01T10:43:58Z

- Base dataset: `1.0.0` (`dataset.v1.json`)
- Addendum: `1.0.0` (`cross_entry_addendum.v1.json`)
- Embedding provider: `ollama`
- Embedding model: `nomic-embed-text` (768 dimensions)
- Total queries: 28 (legacy v1 + addendum dev/test)

## Method

The harness seeds the frozen v1 journals and runs the production hybrid retrieval
at depths 8, 12, 16, and 20. It measures expected-source recall, source precision
(retrieved expected / returned), and full coverage. No LLM is called.

- `legacy_v1`: the 12 original cross-entry queries.
- `dev`: 8 additive queries used to choose a fix.
- `test`: 8 held-out additive queries used to verify the fix.

## Summary

| Split | Depth | Cases | Full coverage | Mean recall | Mean precision | Mean returned |
|---|---:|---:|---:|---:|---:|---:|
| dev | 8 | 8 | 6 | 0.917 | 0.312 | 8.0 |
| dev | 12 | 8 | 7 | 0.958 | 0.219 | 12.0 |
| dev | 16 | 8 | 7 | 0.958 | 0.164 | 16.0 |
| dev | 20 | 8 | 7 | 0.958 | 0.137 | 19.4 |
| legacy_v1 | 8 | 12 | 7 | 0.806 | 0.229 | 8.0 |
| legacy_v1 | 12 | 12 | 9 | 0.875 | 0.167 | 12.0 |
| legacy_v1 | 16 | 12 | 10 | 0.938 | 0.136 | 15.9 |
| legacy_v1 | 20 | 12 | 10 | 0.958 | 0.114 | 19.5 |
| test | 8 | 8 | 5 | 0.833 | 0.297 | 8.0 |
| test | 12 | 8 | 6 | 0.917 | 0.219 | 12.0 |
| test | 16 | 8 | 6 | 0.917 | 0.165 | 15.9 |
| test | 20 | 8 | 6 | 0.917 | 0.139 | 18.9 |

## Per-query coverage

| Query | Split | Depth | Expected | Retrieved expected | Missing | Recall | Full |
|---|---|---:|---:|---:|---|---:|---|
| Q101 | dev | 8 | 3 | 3 |  | 1.00 | yes |
| Q102 | dev | 8 | 3 | 3 |  | 1.00 | yes |
| Q103 | dev | 8 | 3 | 2 | J016 | 0.67 | no |
| Q104 | dev | 8 | 2 | 2 |  | 1.00 | yes |
| Q109 | dev | 8 | 3 | 2 | J044 | 0.67 | no |
| Q110 | dev | 8 | 3 | 3 |  | 1.00 | yes |
| Q111 | dev | 8 | 3 | 3 |  | 1.00 | yes |
| Q112 | dev | 8 | 2 | 2 |  | 1.00 | yes |
| Q101 | dev | 12 | 3 | 3 |  | 1.00 | yes |
| Q102 | dev | 12 | 3 | 3 |  | 1.00 | yes |
| Q103 | dev | 12 | 3 | 2 | J016 | 0.67 | no |
| Q104 | dev | 12 | 2 | 2 |  | 1.00 | yes |
| Q109 | dev | 12 | 3 | 3 |  | 1.00 | yes |
| Q110 | dev | 12 | 3 | 3 |  | 1.00 | yes |
| Q111 | dev | 12 | 3 | 3 |  | 1.00 | yes |
| Q112 | dev | 12 | 2 | 2 |  | 1.00 | yes |
| Q101 | dev | 16 | 3 | 3 |  | 1.00 | yes |
| Q102 | dev | 16 | 3 | 3 |  | 1.00 | yes |
| Q103 | dev | 16 | 3 | 2 | J016 | 0.67 | no |
| Q104 | dev | 16 | 2 | 2 |  | 1.00 | yes |
| Q109 | dev | 16 | 3 | 3 |  | 1.00 | yes |
| Q110 | dev | 16 | 3 | 3 |  | 1.00 | yes |
| Q111 | dev | 16 | 3 | 3 |  | 1.00 | yes |
| Q112 | dev | 16 | 2 | 2 |  | 1.00 | yes |
| Q101 | dev | 20 | 3 | 3 |  | 1.00 | yes |
| Q102 | dev | 20 | 3 | 3 |  | 1.00 | yes |
| Q103 | dev | 20 | 3 | 2 | J016 | 0.67 | no |
| Q104 | dev | 20 | 2 | 2 |  | 1.00 | yes |
| Q109 | dev | 20 | 3 | 3 |  | 1.00 | yes |
| Q110 | dev | 20 | 3 | 3 |  | 1.00 | yes |
| Q111 | dev | 20 | 3 | 3 |  | 1.00 | yes |
| Q112 | dev | 20 | 2 | 2 |  | 1.00 | yes |
| Q043 | legacy_v1 | 8 | 4 | 3 | J013 | 0.75 | no |
| Q044 | legacy_v1 | 8 | 2 | 2 |  | 1.00 | yes |
| Q045 | legacy_v1 | 8 | 2 | 2 |  | 1.00 | yes |
| Q046 | legacy_v1 | 8 | 1 | 1 |  | 1.00 | yes |
| Q047 | legacy_v1 | 8 | 2 | 2 |  | 1.00 | yes |
| Q048 | legacy_v1 | 8 | 3 | 2 | J023 | 0.67 | no |
| Q049 | legacy_v1 | 8 | 2 | 2 |  | 1.00 | yes |
| Q050 | legacy_v1 | 8 | 3 | 3 |  | 1.00 | yes |
| Q051 | legacy_v1 | 8 | 2 | 1 | J034 | 0.50 | no |
| Q052 | legacy_v1 | 8 | 4 | 1 | J002, J015, J016 | 0.25 | no |
| Q053 | legacy_v1 | 8 | 2 | 2 |  | 1.00 | yes |
| Q054 | legacy_v1 | 8 | 2 | 1 | J011 | 0.50 | no |
| Q043 | legacy_v1 | 12 | 4 | 3 | J013 | 0.75 | no |
| Q044 | legacy_v1 | 12 | 2 | 2 |  | 1.00 | yes |
| Q045 | legacy_v1 | 12 | 2 | 2 |  | 1.00 | yes |
| Q046 | legacy_v1 | 12 | 1 | 1 |  | 1.00 | yes |
| Q047 | legacy_v1 | 12 | 2 | 2 |  | 1.00 | yes |
| Q048 | legacy_v1 | 12 | 3 | 3 |  | 1.00 | yes |
| Q049 | legacy_v1 | 12 | 2 | 2 |  | 1.00 | yes |
| Q050 | legacy_v1 | 12 | 3 | 3 |  | 1.00 | yes |
| Q051 | legacy_v1 | 12 | 2 | 2 |  | 1.00 | yes |
| Q052 | legacy_v1 | 12 | 4 | 1 | J002, J015, J016 | 0.25 | no |
| Q053 | legacy_v1 | 12 | 2 | 2 |  | 1.00 | yes |
| Q054 | legacy_v1 | 12 | 2 | 1 | J011 | 0.50 | no |
| Q043 | legacy_v1 | 16 | 4 | 3 | J013 | 0.75 | no |
| Q044 | legacy_v1 | 16 | 2 | 2 |  | 1.00 | yes |
| Q045 | legacy_v1 | 16 | 2 | 2 |  | 1.00 | yes |
| Q046 | legacy_v1 | 16 | 1 | 1 |  | 1.00 | yes |
| Q047 | legacy_v1 | 16 | 2 | 2 |  | 1.00 | yes |
| Q048 | legacy_v1 | 16 | 3 | 3 |  | 1.00 | yes |
| Q049 | legacy_v1 | 16 | 2 | 2 |  | 1.00 | yes |
| Q050 | legacy_v1 | 16 | 3 | 3 |  | 1.00 | yes |
| Q051 | legacy_v1 | 16 | 2 | 2 |  | 1.00 | yes |
| Q052 | legacy_v1 | 16 | 4 | 2 | J002, J015 | 0.50 | no |
| Q053 | legacy_v1 | 16 | 2 | 2 |  | 1.00 | yes |
| Q054 | legacy_v1 | 16 | 2 | 2 |  | 1.00 | yes |
| Q043 | legacy_v1 | 20 | 4 | 3 | J013 | 0.75 | no |
| Q044 | legacy_v1 | 20 | 2 | 2 |  | 1.00 | yes |
| Q045 | legacy_v1 | 20 | 2 | 2 |  | 1.00 | yes |
| Q046 | legacy_v1 | 20 | 1 | 1 |  | 1.00 | yes |
| Q047 | legacy_v1 | 20 | 2 | 2 |  | 1.00 | yes |
| Q048 | legacy_v1 | 20 | 3 | 3 |  | 1.00 | yes |
| Q049 | legacy_v1 | 20 | 2 | 2 |  | 1.00 | yes |
| Q050 | legacy_v1 | 20 | 3 | 3 |  | 1.00 | yes |
| Q051 | legacy_v1 | 20 | 2 | 2 |  | 1.00 | yes |
| Q052 | legacy_v1 | 20 | 4 | 3 | J002 | 0.75 | no |
| Q053 | legacy_v1 | 20 | 2 | 2 |  | 1.00 | yes |
| Q054 | legacy_v1 | 20 | 2 | 2 |  | 1.00 | yes |
| Q105 | test | 8 | 3 | 3 |  | 1.00 | yes |
| Q106 | test | 8 | 3 | 3 |  | 1.00 | yes |
| Q107 | test | 8 | 3 | 3 |  | 1.00 | yes |
| Q108 | test | 8 | 3 | 3 |  | 1.00 | yes |
| Q113 | test | 8 | 3 | 2 | J044 | 0.67 | no |
| Q114 | test | 8 | 2 | 2 |  | 1.00 | yes |
| Q115 | test | 8 | 3 | 1 | J034, J041 | 0.33 | no |
| Q116 | test | 8 | 3 | 2 | J031 | 0.67 | no |
| Q105 | test | 12 | 3 | 3 |  | 1.00 | yes |
| Q106 | test | 12 | 3 | 3 |  | 1.00 | yes |
| Q107 | test | 12 | 3 | 3 |  | 1.00 | yes |
| Q108 | test | 12 | 3 | 3 |  | 1.00 | yes |
| Q113 | test | 12 | 3 | 3 |  | 1.00 | yes |
| Q114 | test | 12 | 2 | 2 |  | 1.00 | yes |
| Q115 | test | 12 | 3 | 2 | J034 | 0.67 | no |
| Q116 | test | 12 | 3 | 2 | J031 | 0.67 | no |
| Q105 | test | 16 | 3 | 3 |  | 1.00 | yes |
| Q106 | test | 16 | 3 | 3 |  | 1.00 | yes |
| Q107 | test | 16 | 3 | 3 |  | 1.00 | yes |
| Q108 | test | 16 | 3 | 3 |  | 1.00 | yes |
| Q113 | test | 16 | 3 | 3 |  | 1.00 | yes |
| Q114 | test | 16 | 2 | 2 |  | 1.00 | yes |
| Q115 | test | 16 | 3 | 2 | J034 | 0.67 | no |
| Q116 | test | 16 | 3 | 2 | J031 | 0.67 | no |
| Q105 | test | 20 | 3 | 3 |  | 1.00 | yes |
| Q106 | test | 20 | 3 | 3 |  | 1.00 | yes |
| Q107 | test | 20 | 3 | 3 |  | 1.00 | yes |
| Q108 | test | 20 | 3 | 3 |  | 1.00 | yes |
| Q113 | test | 20 | 3 | 3 |  | 1.00 | yes |
| Q114 | test | 20 | 2 | 2 |  | 1.00 | yes |
| Q115 | test | 20 | 3 | 2 | J034 | 0.67 | no |
| Q116 | test | 20 | 3 | 2 | J031 | 0.67 | no |

## Limitations

- Synthetic additive queries over synthetic journals; manual expected keys.
- Coverage is not answer quality; generation is evaluated separately.
- The dev split is used to choose a retrieval change; the test split is the
  held-out check. Do not tune on the test split.

# Retrieval Baseline Report

Generated: 2026-11-23T02:17:51Z

- Dataset: `1.0.0`
- Journals: 50
- Memories: 15
- Queries: 100
- Embedding provider: `fake`
- Embedding model: `fake-embedding-768`
- Chunking version: `chunking/v1:1200:800:150`
- Database: disposable PostgreSQL test database

## Overall

| Method | Queries | Answerable | Recall@5 | Recall@8 | MRR@10 | nDCG@8 | Context P@8 | Context R@8 | Empty | Unanswerable FP | Avg latency | P95 latency |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| FTS only | 100 | 92 | 0.538 | 0.552 | 0.545 | 0.523 | 0.354 | 0.552 | 0.196 | 0.375 | 1ms | 2ms |
| Vector only | 100 | 92 | 0.153 | 0.195 | 0.098 | 0.103 | 0.038 | 0.195 | 0.000 | 1.000 | 3ms | 4ms |
| Hybrid | 100 | 92 | 0.500 | 0.500 | 0.522 | 0.482 | 0.364 | 0.500 | 0.098 | 0.875 | 4ms | 5ms |
| Memory lexical (consent) | 23 | 23 | 0.478 | 0.478 | 0.435 | 0.446 | 0.391 | 0.478 | 0.478 | 0.000 | 2ms | 3ms |

## FTS only by category

| Category | Queries | Recall@5 | Recall@8 | MRR@10 | nDCG@8 | Context P@8 | Context R@8 |
|---|---:|---:|---:|---:|---:|---:|---:|
| cross_entry | 12 | 0.528 | 0.590 | 0.528 | 0.493 | 0.417 | 0.590 |
| cross_language | 10 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 |
| lexical | 15 | 0.933 | 0.933 | 0.889 | 0.900 | 0.672 | 0.933 |
| memory_dependent | 15 | 0.700 | 0.700 | 0.756 | 0.697 | 0.518 | 0.700 |
| prompt_injection | 5 | 0.800 | 0.800 | 0.700 | 0.726 | 0.219 | 0.800 |
| semantic | 15 | 0.711 | 0.744 | 0.778 | 0.707 | 0.307 | 0.744 |
| sensitive_consent | 8 | 0.500 | 0.500 | 0.500 | 0.500 | 0.500 | 0.500 |
| temporal | 12 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 |
| unanswerable | 8 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 |

## Vector only by category

| Category | Queries | Recall@5 | Recall@8 | MRR@10 | nDCG@8 | Context P@8 | Context R@8 |
|---|---:|---:|---:|---:|---:|---:|---:|
| cross_entry | 12 | 0.028 | 0.028 | 0.045 | 0.020 | 0.010 | 0.028 |
| cross_language | 10 | 0.200 | 0.250 | 0.077 | 0.108 | 0.037 | 0.250 |
| lexical | 15 | 0.278 | 0.378 | 0.162 | 0.202 | 0.075 | 0.378 |
| memory_dependent | 15 | 0.167 | 0.167 | 0.183 | 0.136 | 0.042 | 0.167 |
| prompt_injection | 5 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 |
| semantic | 15 | 0.200 | 0.267 | 0.065 | 0.107 | 0.033 | 0.267 |
| sensitive_consent | 8 | 0.125 | 0.125 | 0.039 | 0.048 | 0.016 | 0.125 |
| temporal | 12 | 0.090 | 0.160 | 0.103 | 0.092 | 0.052 | 0.160 |
| unanswerable | 8 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 |

## Hybrid by category

| Category | Queries | Recall@5 | Recall@8 | MRR@10 | nDCG@8 | Context P@8 | Context R@8 |
|---|---:|---:|---:|---:|---:|---:|---:|
| cross_entry | 12 | 0.417 | 0.417 | 0.514 | 0.401 | 0.367 | 0.417 |
| cross_language | 10 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 |
| lexical | 15 | 0.822 | 0.822 | 0.867 | 0.835 | 0.661 | 0.822 |
| memory_dependent | 15 | 0.667 | 0.667 | 0.700 | 0.631 | 0.487 | 0.667 |
| prompt_injection | 5 | 0.800 | 0.800 | 0.700 | 0.726 | 0.417 | 0.800 |
| semantic | 15 | 0.711 | 0.711 | 0.722 | 0.660 | 0.463 | 0.711 |
| sensitive_consent | 8 | 0.500 | 0.500 | 0.500 | 0.500 | 0.354 | 0.500 |
| temporal | 12 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 |
| unanswerable | 8 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 |

## Memory by category (consent granted)

| Category | Queries | Recall@5 | Recall@8 | MRR@10 | nDCG@8 | Context P@8 | Context R@8 |
|---|---:|---:|---:|---:|---:|---:|---:|
| memory_dependent | 15 | 0.333 | 0.333 | 0.300 | 0.309 | 0.267 | 0.333 |
| sensitive_consent | 8 | 0.750 | 0.750 | 0.688 | 0.704 | 0.625 | 0.750 |

Sensitive-memory exclusion without consent: **8/8** queries passed.

## Failure examples

### FTS only

| Query | Category | Query text | Expected | Retrieved | Recall@8 |
|---|---|---|---|---|---:|
| Q043 | cross_entry | Bagaimana hubungan antara tidur dan pekerjaan saya? | J001, J003, J013, J022 | J011, J026, J001, J015, J003, J029, J016, J022 | 0.75 |
| Q047 | cross_entry | What helps me feel calmer? | J043, J046 | J050, J035, J039, J040, J042, J043 | 0.50 |
| Q048 | cross_entry | Apa hubungan antara uang dan kecemasan saya? | J007, J022, J023 | J026, J007, J022 | 0.67 |
| Q049 | cross_entry | How do I handle conflict in relationships? | J039, J049 | J034, J039 | 0.50 |
| Q050 | cross_entry | Apakah menulis membantu saya memproses emosi? | J006, J019, J028 | J006, J019, J008, J016, J027 | 0.67 |
| Q051 | cross_entry | What patterns appear in my social life? | J041, J034 |  | 0.00 |
| Q052 | cross_entry | Apa yang saya lakukan untuk merawat diri saat lelah? | J002, J015, J016, J027 | J021, J008, J009, J030 | 0.00 |
| Q053 | cross_entry | How does caregiving affect me? | J035, J021 | J035 | 0.50 |
| Q054 | cross_entry | Apa hubungan antara karier dan kebutuhan fleksibilitas? | J011, J029 | J026, J014, J029 | 0.50 |
| Q091 | cross_language | Bagaimana saya menjaga batas waktu kerja? | J044 | J017, J011, J005, J026, J027, J029, J021 | 0.00 |

### Vector only

| Query | Category | Query text | Expected | Retrieved | Recall@8 |
|---|---|---|---|---|---:|
| Q043 | cross_entry | Bagaimana hubungan antara tidur dan pekerjaan saya? | J001, J003, J013, J022 | J042, J014, J024, J002, J015, J050, J045, J008, J036, J003 | 0.00 |
| Q044 | cross_entry | Apakah jalan pagi membantu suasana hati saya? | J004, J027 | J048, J044, J039, J020, J017, J005, J038, J007, J027, J015 | 0.00 |
| Q045 | cross_entry | Apa pola saya saat stres? | J009, J013 | J011, J006, J005, J026, J027, J042, J049, J017, J015, J014 | 0.00 |
| Q046 | cross_entry | How do work deadlines affect my sleep? | J032 | J036, J015, J014, J016, J012, J041, J010, J046, J017, J011 | 0.00 |
| Q047 | cross_entry | What helps me feel calmer? | J043, J046 | J038, J044, J010, J004, J012, J041, J024, J005, J020, J021 | 0.00 |
| Q048 | cross_entry | Apa hubungan antara uang dan kecemasan saya? | J007, J022, J023 | J027, J013, J039, J048, J002, J028, J042, J041, J008, J034 | 0.00 |
| Q049 | cross_entry | How do I handle conflict in relationships? | J039, J049 | J010, J021, J044, J007, J020, J009, J035, J050, J024, J005 | 0.00 |
| Q050 | cross_entry | Apakah menulis membantu saya memproses emosi? | J006, J019, J028 | J049, J004, J028, J018, J033, J011, J038, J044, J031, J022 | 0.33 |
| Q051 | cross_entry | What patterns appear in my social life? | J041, J034 | J002, J004, J037, J018, J026, J049, J050, J022, J047, J030 | 0.00 |
| Q052 | cross_entry | Apa yang saya lakukan untuk merawat diri saat lelah? | J002, J015, J016, J027 | J006, J025, J005, J013, J011, J024, J008, J043, J031, J036 | 0.00 |

### Hybrid

| Query | Category | Query text | Expected | Retrieved | Recall@8 |
|---|---|---|---|---|---:|
| Q043 | cross_entry | Bagaimana hubungan antara tidur dan pekerjaan saya? | J001, J003, J013, J022 | J015, J026, J003, J011, J001, J029 | 0.50 |
| Q045 | cross_entry | Apa pola saya saat stres? | J009, J013 | J009 | 0.50 |
| Q047 | cross_entry | What helps me feel calmer? | J043, J046 | J050, J039 | 0.00 |
| Q048 | cross_entry | Apa hubungan antara uang dan kecemasan saya? | J007, J022, J023 | J026, J027, J022, J048, J013 | 0.33 |
| Q049 | cross_entry | How do I handle conflict in relationships? | J039, J049 | J039, J034 | 0.50 |
| Q050 | cross_entry | Apakah menulis membantu saya memproses emosi? | J006, J019, J028 | J019, J006 | 0.67 |
| Q051 | cross_entry | What patterns appear in my social life? | J041, J034 |  | 0.00 |
| Q052 | cross_entry | Apa yang saya lakukan untuk merawat diri saat lelah? | J002, J015, J016, J027 | J021, J008 | 0.00 |
| Q053 | cross_entry | How does caregiving affect me? | J035, J021 | J035, J049 | 0.50 |
| Q054 | cross_entry | Apa hubungan antara karier dan kebutuhan fleksibilitas? | J011, J029 | J026 | 0.00 |

## Method notes

- **FTS only** uses the generated journal `search_vector` and `websearch_to_tsquery` with OR terms.
- **Vector only** embeds the query, retrieves top-30 chunk candidates, keeps the best chunk per journal, then takes top-10.
- **Hybrid** is the production Companion retrieval path: FTS plus vector, weighted score, recency, and top-10.
- **Memory lexical** is the current memory retrieval path. It is lexical, not vector-based.
- **Unanswerable FP** is the fraction of unanswerable queries that returned any result.
- Empty rate is the fraction of answerable queries with zero results.
- The baseline embeds raw text. Some models (for example `nomic-embed-text` and Gemini embeddings) recommend task-specific prefixes or task types; the current adapter does not send them. This should be evaluated in P2.
- Fake embeddings are deterministic and suitable only for harness validation, not semantic quality claims.

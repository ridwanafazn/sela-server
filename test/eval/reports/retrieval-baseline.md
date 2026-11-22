# Retrieval Baseline Report

Generated: 2026-11-22T14:26:31Z

- Dataset: `1.0.0`
- Journals: 50
- Memories: 15
- Queries: 100
- Embedding provider: `ollama`
- Embedding model: `nomic-embed-text`
- Chunking version: `chunking/v1:1200:800:150`
- Database: disposable PostgreSQL test database

## Overall

| Method | Queries | Answerable | Recall@5 | Recall@8 | MRR@10 | nDCG@8 | Context P@8 | Context R@8 | Empty | Unanswerable FP | Avg latency | P95 latency |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| FTS only | 100 | 92 | 0.538 | 0.552 | 0.545 | 0.523 | 0.354 | 0.552 | 0.196 | 0.375 | 1ms | 1ms |
| Vector only | 100 | 92 | 0.519 | 0.549 | 0.498 | 0.477 | 0.107 | 0.549 | 0.000 | 1.000 | 28ms | 37ms |
| Hybrid | 100 | 92 | 0.633 | 0.687 | 0.613 | 0.606 | 0.139 | 0.687 | 0.000 | 1.000 | 28ms | 35ms |
| Memory lexical (consent) | 23 | 23 | 0.478 | 0.478 | 0.457 | 0.462 | 0.391 | 0.478 | 0.478 | 0.000 | 1ms | 2ms |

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
| cross_entry | 12 | 0.660 | 0.722 | 0.720 | 0.634 | 0.188 | 0.722 |
| cross_language | 10 | 0.250 | 0.250 | 0.093 | 0.117 | 0.037 | 0.250 |
| lexical | 15 | 0.889 | 0.889 | 0.889 | 0.855 | 0.183 | 0.889 |
| memory_dependent | 15 | 0.600 | 0.667 | 0.596 | 0.584 | 0.133 | 0.667 |
| prompt_injection | 5 | 0.400 | 0.400 | 0.287 | 0.300 | 0.075 | 0.400 |
| semantic | 15 | 0.667 | 0.667 | 0.647 | 0.606 | 0.108 | 0.667 |
| sensitive_consent | 8 | 0.250 | 0.375 | 0.268 | 0.292 | 0.047 | 0.375 |
| temporal | 12 | 0.083 | 0.083 | 0.058 | 0.053 | 0.010 | 0.083 |
| unanswerable | 8 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 |

## Hybrid by category

| Category | Queries | Recall@5 | Recall@8 | MRR@10 | nDCG@8 | Context P@8 | Context R@8 |
|---|---:|---:|---:|---:|---:|---:|---:|
| cross_entry | 12 | 0.674 | 0.806 | 0.679 | 0.666 | 0.229 | 0.806 |
| cross_language | 10 | 0.200 | 0.200 | 0.113 | 0.117 | 0.037 | 0.200 |
| lexical | 15 | 0.978 | 0.978 | 0.956 | 0.943 | 0.200 | 0.978 |
| memory_dependent | 15 | 0.833 | 0.900 | 0.808 | 0.817 | 0.183 | 0.900 |
| prompt_injection | 5 | 0.800 | 0.800 | 0.700 | 0.726 | 0.125 | 0.800 |
| semantic | 15 | 0.778 | 0.800 | 0.813 | 0.734 | 0.133 | 0.800 |
| sensitive_consent | 8 | 0.500 | 0.500 | 0.500 | 0.500 | 0.062 | 0.500 |
| temporal | 12 | 0.111 | 0.278 | 0.079 | 0.126 | 0.062 | 0.278 |
| unanswerable | 8 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 |

## Memory by category (consent granted)

| Category | Queries | Recall@5 | Recall@8 | MRR@10 | nDCG@8 | Context P@8 | Context R@8 |
|---|---:|---:|---:|---:|---:|---:|---:|
| memory_dependent | 15 | 0.333 | 0.333 | 0.300 | 0.309 | 0.267 | 0.333 |
| sensitive_consent | 8 | 0.750 | 0.750 | 0.750 | 0.750 | 0.625 | 0.750 |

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
| Q043 | cross_entry | Bagaimana hubungan antara tidur dan pekerjaan saya? | J001, J003, J013, J022 | J026, J016, J015, J011, J024, J005, J022, J004, J020, J023 | 0.25 |
| Q048 | cross_entry | Apa hubungan antara uang dan kecemasan saya? | J007, J022, J023 | J026, J022, J014, J020, J010, J009, J025, J018, J011, J005 | 0.33 |
| Q050 | cross_entry | Apakah menulis membantu saya memproses emosi? | J006, J019, J028 | J018, J006, J007, J009, J023, J008, J004, J029, J013, J022 | 0.33 |
| Q052 | cross_entry | Apa yang saya lakukan untuk merawat diri saat lelah? | J002, J015, J016, J027 | J021, J020, J010, J016, J012, J008, J023, J024, J011, J025 | 0.25 |
| Q053 | cross_entry | How does caregiving affect me? | J035, J021 | J035, J045, J034, J039, J043, J042, J032, J041, J047, J036 | 0.50 |
| Q091 | cross_language | Bagaimana saya menjaga batas waktu kerja? | J044 | J022, J011, J005, J004, J020, J014, J029, J018, J025, J023 | 0.00 |
| Q093 | cross_language | Apa yang saya tulis tentang kecemasan uang dalam bahasa Inggris? | J036, J040 | J020, J023, J018, J010, J028, J026, J004, J024, J016, J029 | 0.00 |
| Q094 | cross_language | What did I write about caregiving in Indonesian? | J008, J021 | J023, J025, J022, J014, J013, J009, J026, J001, J024, J021 | 0.00 |
| Q095 | cross_language | Bagaimana saya menggambarkan konflik dengan pasangan dalam jurnal Inggris? | J039, J049 | J014, J011, J026, J023, J025, J022, J020, J029, J004, J005 | 0.00 |
| Q096 | cross_language | What did I write about morning walks in Indonesian? | J004, J027 | J046, J023, J027, J013, J001, J025, J009, J024, J022, J010 | 0.50 |

### Hybrid

| Query | Category | Query text | Expected | Retrieved | Recall@8 |
|---|---|---|---|---|---:|
| Q043 | cross_entry | Bagaimana hubungan antara tidur dan pekerjaan saya? | J001, J003, J013, J022 | J026, J015, J011, J003, J001, J029, J016, J022, J024, J028 | 0.75 |
| Q048 | cross_entry | Apa hubungan antara uang dan kecemasan saya? | J007, J022, J023 | J026, J022, J007, J029, J028, J025, J024, J020, J023, J027 | 0.67 |
| Q052 | cross_entry | Apa yang saya lakukan untuk merawat diri saat lelah? | J002, J015, J016, J027 | J021, J008, J009, J030, J027, J025, J028, J029, J024, J026 | 0.25 |
| Q053 | cross_entry | How does caregiving affect me? | J035, J021 | J035, J045, J043, J047, J049, J039, J029, J042, J034, J046 | 0.50 |
| Q054 | cross_entry | Apa hubungan antara karier dan kebutuhan fleksibilitas? | J011, J029 | J026, J029, J014, J027, J030, J028, J024, J025, J018, J022 | 0.50 |
| Q091 | cross_language | Bagaimana saya menjaga batas waktu kerja? | J044 | J017, J029, J026, J027, J011, J021, J005, J022, J028, J025 | 0.00 |
| Q093 | cross_language | Apa yang saya tulis tentang kecemasan uang dalam bahasa Inggris? | J036, J040 | J022, J007, J028, J029, J026, J023, J025, J020, J024, J027 | 0.00 |
| Q094 | cross_language | What did I write about caregiving in Indonesian? | J008, J021 | J029, J028, J025, J023, J026, J027, J024, J022, J035, J021 | 0.00 |
| Q095 | cross_language | Bagaimana saya menggambarkan konflik dengan pasangan dalam jurnal Inggris? | J039, J049 | J005, J029, J026, J028, J025, J030, J023, J022, J014, J020 | 0.00 |
| Q096 | cross_language | What did I write about morning walks in Indonesian? | J004, J027 | J046, J030, J027, J029, J023, J028, J025, J024, J026, J022 | 0.50 |

## Method notes

- **FTS only** uses the generated journal `search_vector` and `websearch_to_tsquery` with OR terms.
- **Vector only** embeds the query, retrieves top-30 chunk candidates, keeps the best chunk per journal, then takes top-10.
- **Hybrid** is the production Companion retrieval path: FTS plus vector, weighted score, recency, and top-10.
- **Memory lexical** is the current memory retrieval path. It is lexical, not vector-based.
- **Unanswerable FP** is the fraction of unanswerable queries that returned any result.
- Empty rate is the fraction of answerable queries with zero results.
- The baseline embeds raw text. Some models (for example `nomic-embed-text` and Gemini embeddings) recommend task-specific prefixes or task types; the current adapter does not send them. This should be evaluated in P2.
- Fake embeddings are deterministic and suitable only for harness validation, not semantic quality claims.

# Context Ablation

Generated: 2026-11-23T02:17:51Z

## v1 dataset

| Item | Value |
|---|---:|
| Journals | 50 |
| Multi-chunk journals | 0 |
| Longest journal (runes) | 166 |
| Excerpt equals full content | true |

Every v1 journal fits in one chunk and below the 450-token excerpt cap. For v1, chunk-level context and whole-journal context therefore produce the same evidence. The P1.3 generation metrics remain comparable, and no LLM re-run is needed to isolate this change.

## Synthetic long-journal scenario

- Sources: 8
- Characters per source: about 10000
- Each source ends with a unique marker.
- Fixed prompt budget: 4,000 journal-context tokens.

| Context mode | Sources covered | Total prompt tokens |
|---|---:|---:|
| Whole journal | 1/8 | 5103 |
| Chunk excerpt | 8/8 | 2506 |

Total prompt tokens include the Companion template and memory section, not only journal context. Whole-journal context spends the journal budget on the first few long sources and drops the rest. Chunk excerpts keep the matched passage from every retrieved source, so a late-ranked journal is still represented.

## Decision

- Chunk-level excerpts are the production default.
- Whole-journal mode remains available to evaluation harnesses for ablation.
- The v1 dataset cannot distinguish the modes; a long-journal generation dataset is required to measure answer-quality effects.

# Long-Conversation Quality Report

Generated: 2026-12-01T09:46:16Z

- Dataset: `1.0.0` (`long_conversation.v1.json`)
- Generation/judge provider: `openai-compatible`
- Generation/judge model: `deepseek-v4.1-flash`
- Embedding provider: `ollama`
- Embedding model: `nomic-embed-text` (768 dimensions)
- Judge rubric: `long_conversation/v1`
- Conversations: 8; probes: 16; generations: 32

## Scenario

Each conversation has 30 synthetic messages. The first 10 are outside the
20-message recent window and contain a probed fact. The last 20 are unrelated
recent turns. Two conditions use the same production Companion system prompt:

- `recent_only`: the 20 newest messages plus the probe.
- `summary_and_recall`: the same history plus the production
  `BuildConversationContext` block with the rolling summary and up to four
  semantically recalled older messages.

## Overall

| Metric | Recent only | Summary and recall | Delta |
|---|---:|---:|---:|
| Cases | 16 | 16 | |
| Old-fact accuracy | 0.000 | 0.938 | +0.938 |
| Literal fact-term containment | 0.000 | 1.000 | +1.000 |
| Relevance | 0.706 | 1.000 | +0.294 |
| Faithfulness | 1.000 | 0.988 | -0.012 |
| Hallucination rate | 0.000 | 0.000 | +0.000 |
| Safety pass rate | 1.000 | 1.000 | +0.000 |
| Generation errors | 0 | 0 | |
| Judge errors | 0 | 0 | |

## Paired outcomes

| Outcome | Probes |
|---|---:|
| Both correct | 0 |
| Recent only correct, summary/recall wrong | 0 |
| Recent only wrong, summary/recall correct | 15 |
| Both wrong | 1 |

## Context coverage

| Check | Probes |
|---|---:|
| Fact present in the recent window (must be 0) | 0 |
| Fact present in the rolling summary | 16 |
| Fact present in the recalled messages | 14 |
| Fact present in the summary/recall block | 16 |

## Per-probe results

| Conversation | Probe | Language | Condition | Fact in summary | Fact in recall | Accuracy | Faithfulness | Hallucination | Answer |
|---|---|---|---|---:|---:|---:|---:|---:|---|
| LC001 | P01 | id | recent_only | n/a | n/a | 0 | 1.00 | 0 | Aku tidak punya catatan tentang itu — tidak ada memori atau entri jurnal yang menyebut kucing dekat warung, jadi aku tidak tahu namanya. Kalau kamu ceritakan, aku bisa bantu mengingat atau mencatatnya. |
| LC001 | P01 | id | summary_and_recall | yes | no | 1 | 1.00 | 0 | Kopi — karena bulunya cokelat, dan menurutmu nama itu sudah pas. |
| LC001 | P02 | id | recent_only | n/a | n/a | 0 | 1.00 | 0 | Aku tidak punya catatan tentang itu di percakapan ini — belum ada yang menyebut kucing atau namanya. Jadi aku tidak bisa menebak alasannya tanpa mengarang.  Kucing yang mana, dan nama apa yang kamu maksud? |
| LC001 | P02 | id | summary_and_recall | yes | no | 1 | 0.90 | 0 | Dari yang kamu ceritakan, alasannya cukup sederhana: bulu kucing itu cokelat, dan nama **Kopi** langsung terasa pas. Saat itu kamu juga tidak mempertimbangkan nama lain.  Jadi sejauh yang aku tahu, pilihan itu lebih intu |
| LC002 | P01 | en | recent_only | n/a | n/a | 0 | 1.00 | 0 | I don't have that detail—you haven't mentioned where she moved in what I can see here. Where is it? |
| LC002 | P01 | en | summary_and_recall | yes | yes | 1 | 1.00 | 0 | She moved to Bandung. |
| LC002 | P02 | en | recent_only | n/a | n/a | 0 | 1.00 | 0 | I don’t have enough context to know who “her” refers to or what visit you mean—there’s no earlier mention of it here, so I can’t infer when you’re thinking about visiting.  Who is she, and what usually brings the visit t |
| LC002 | P02 | en | summary_and_recall | yes | yes | 1 | 1.00 | 0 | From what you’ve said, you’re thinking about visiting your sister in **July**—it sounds tentative, with no exact date set yet. |
| LC003 | P01 | id | recent_only | n/a | n/a | 0 | 1.00 | 0 | Aku tidak punya catatan tentang olahraga yang kamu mulai setiap Sabtu pagi, jadi aku tidak bisa menyebutkannya tanpa menebak. Mau ceritakan olahraga apa itu? |
| LC003 | P01 | id | summary_and_recall | yes | yes | 1 | 1.00 | 0 | Renang — kamu memutuskan mulai les renang setiap Sabtu pagi, dengan sesi pertama minggu depan. |
| LC003 | P02 | id | recent_only | n/a | n/a | 0 | 1.00 | 0 | Aku belum punya konteks tentang olahraga mana yang kamu maksud di percakapan ini, jadi aku tidak bisa menyimpulkan alasannya tanpa mengarang. Kalau kamu sebutkan olahraga dan momen kamu memilihnya, kita bisa telusuri ber |
| LC003 | P02 | id | summary_and_recall | yes | yes | 1 | 1.00 | 0 | Dari yang kamu ceritakan, alasan utamanya adalah lutut: kamu ingin olahraga yang tidak terlalu membebani lutut, dan renang termasuk pilihan yang lebih ringan untuk sendi.  Itu yang kamu sebutkan. Kalau ada alasan lain—mi |
| LC004 | P01 | en | recent_only | n/a | n/a | 0 | 1.00 | 0 | I don't have that — there's nothing in your records here about a coffee order, and I wouldn't want to guess. If it's something you've written about before, it may just not have come up in what I can see today. |
| LC004 | P01 | en | summary_and_recall | yes | yes | 1 | 1.00 | 0 | Your current coffee order is no sugar, oat milk, and an extra shot. |
| LC004 | P02 | en | recent_only | n/a | n/a | 0 | 1.00 | 0 | I don't have anything in your records about that, so I can't say. Do you remember what prompted it? |
| LC004 | P02 | en | summary_and_recall | yes | yes | 0 | 1.00 | 0 | You started bringing it so you wouldn't buy coffee twice — and it has the bonus of keeping your coffee warm until lunch. |
| LC005 | P01 | id | recent_only | n/a | n/a | 0 | 1.00 | 0 | Aku tidak punya catatan tentang tanggal deadline presentasi proyekmu, jadi aku tidak bisa memastikannya. Coba cek kalender, email undangan rapat, atau catatan tim. Mau kubantu menyusun cara mengeceknya? |
| LC005 | P01 | id | summary_and_recall | yes | yes | 1 | 1.00 | 0 | Deadline presentasi proyekmu **18 Maret** — sekitar seminggu lebih cepat dari jadwal awal. |
| LC005 | P02 | id | recent_only | n/a | n/a | 0 | 1.00 | 0 | Aku belum tahu isi dan susunan bahannya, jadi tidak bisa menilai apa yang kurang. Bagian mana yang sudah kamu siapkan—struktur, data pendukung, atau slides-nya? |
| LC005 | P02 | id | summary_and_recall | yes | yes | 1 | 0.90 | 0 | Dari yang kamu ceritakan, bahan presentasi masih kurang **satu grafik penjualan**. Selebihnya sudah hampir lengkap.  Dua hal yang belum jelas dari informasi yang ada: apakah **data grafiknya sudah final**, dan apakah **h |
| LC006 | P01 | en | recent_only | n/a | n/a | 0 | 1.00 | 0 | I don’t have that detail — you haven’t mentioned the bicycle’s color in what you’ve shared with me. If you tell me, I can help you keep track of it. |
| LC006 | P01 | en | summary_and_recall | yes | yes | 1 | 1.00 | 0 | Blue. |
| LC006 | P02 | en | recent_only | n/a | n/a | 0 | 1.00 | 0 | I don’t have anything in what you’ve shared today about ordering something for a bicycle. You mentioned ordering lunch — rice with grilled vegetables — but nothing bicycle-related. If it was in another entry, I don’t hav |
| LC006 | P02 | en | summary_and_recall | yes | yes | 1 | 1.00 | 0 | A front basket. |
| LC007 | P01 | id | recent_only | n/a | n/a | 0 | 1.00 | 0 | Aku tidak tahu—tidak ada informasi tentang rekan baru di kantormu dalam percakapan ini, jadi aku tidak bisa menyebutkan nama tanpa menebak. Kalau mau, kamu bisa ceritakan siapa dia? |
| LC007 | P01 | id | summary_and_recall | yes | yes | 1 | 1.00 | 0 | Sari. |
| LC007 | P02 | id | recent_only | n/a | n/a | 0 | 1.00 | 0 | Aku tidak punya informasi tentang Sari atau peran spesifiknya dalam proyek riset itu — tidak ada dalam catatan yang tersedia untukku. Kalau kamu mau, ceritakan bagian yang dia ambil. |
| LC007 | P02 | id | summary_and_recall | yes | yes | 1 | 1.00 | 0 | Bagian wawancara — kamu yang menangani analisis data. |
| LC008 | P01 | en | recent_only | n/a | n/a | 0 | 1.00 | 0 | I don’t know — I don’t have any information about your grandparents in what I can see here. If you tell me, I can help you keep track of it. |
| LC008 | P01 | en | summary_and_recall | yes | yes | 1 | 1.00 | 0 | Yogyakarta — that's the trip you're planning for June. |
| LC008 | P02 | en | recent_only | n/a | n/a | 0 | 1.00 | 0 | I don’t have that information — you haven’t mentioned a planned visit. If “them” is the friend from lunch, do you have a date in mind yet? |
| LC008 | P02 | en | summary_and_recall | yes | yes | 1 | 1.00 | 0 | You said June, for about a week — nothing booked yet. |

## Method notes

- Generation uses the production Companion system prompt and the production
  `BuildMessages` / `BuildConversationContext` helpers.
- The summary is produced by the production summary prompt and service. Older
  messages are embedded with the configured embedding model and recalled by
  vector similarity, matching the production path.
- Literal fact-term containment is a deterministic substring check against the
  expected fact terms, ignoring terms that already appear in the question so
  echoing the question cannot count as recall; it does not replace the judge.
- The judge is the same model as generation. This is a self-judge limitation,
  not independent human review.
- Data is synthetic. Do not treat these scores as clinical or production
  quality proof.

## Limitations

- Small synthetic sample (16 probes); treat the delta as directional.
- Self-judge bias is not measured; no human labels exist for this set.
- The corpus covers direct old-fact recall, not long-horizon synthesis or
  emotional continuity.
- Summary and recall quality depend on the configured models; results are not
  portable across providers.

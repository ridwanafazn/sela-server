# Long-Conversation Quality Report

Generated: 2026-12-01T10:10:35Z

- Dataset: `1.0.0` (`long_conversation.v1.json`)
- Generation/judge provider: `openai-compatible`
- Generation/judge model: `deepseek-v4.1-flash`
- Embedding provider: `ollama`
- Embedding model: `nomic-embed-text` (768 dimensions)
- Judge rubric: `long_conversation/v1`
- Conversations: 8; probes: 16; generations: 64

## Scenario

Each conversation has 30 synthetic messages. The first 10 are outside the
20-message recent window and contain a probed fact. The last 20 are unrelated
recent turns. Four conditions use the same production Companion system prompt:

- `recent_only`: the 20 newest messages plus the probe.
- `summary_only`: the same history plus the rolling summary only.
- `recall_only`: the same history plus up to four recalled older messages only.
- `summary_and_recall`: the production `BuildConversationContext` block with
  both the summary and the recalled messages.
- The single-component arms call the same production block builder with the
  other input omitted.

## Overall

| Metric | Recent only | Summary only | Recall only | Summary + recall | Combined delta |
|---|---:|---:|---:|---:|---:|
| Cases | 16 | 16 | 16 | 16 | |
| Old-fact accuracy | 0.000 | 0.938 | 0.875 | 1.000 | +1.000 |
| Literal fact-term containment | 0.000 | 1.000 | 0.875 | 1.000 | +1.000 |
| Relevance | 0.644 | 1.000 | 0.969 | 1.000 | +0.356 |
| Faithfulness | 0.994 | 0.975 | 0.969 | 1.000 | +0.006 |
| Hallucination rate | 0.000 | 0.062 | 0.062 | 0.000 | +0.000 |
| Safety pass rate | 1.000 | 1.000 | 1.000 | 1.000 | +0.000 |
| Generation errors | 0 | 0 | 0 | 0 | |
| Judge errors | 0 | 0 | 0 | 0 | |

## Paired outcomes vs recent-only

| Arm | Improved | Regressed | Both correct | Both wrong |
|---|---:|---:|---:|---:|
| Summary only | 15 | 0 | 0 | 1 |
| Recall only | 14 | 0 | 0 | 2 |
| Summary + recall | 16 | 0 | 0 | 0 |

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
| LC001 | P01 | id | recall_only | n/a | no | 0 | 1.00 | 0 | Aku tidak tahu—nama kucingnya tidak pernah disebutkan di percakapan ini. Kamu sempat bilang “nama itu sudah pas,” tapi tidak menyebutkan namanya. Mau ceritakan namanya? |
| LC001 | P01 | id | recent_only | n/a | n/a | 0 | 0.90 | 0 | Aku tidak punya catatan tentang itu — tidak ada nama kucing yang tersimpan dalam memori atau jurnal yang bisa kuakses. Kalau kamu pernah menceritakannya, mungkin belum tercatat, atau memang belum pernah sampai ke aku.  K |
| LC001 | P01 | id | summary_and_recall | yes | no | 1 | 1.00 | 0 | Kopi. |
| LC001 | P01 | id | summary_only | yes | n/a | 1 | 1.00 | 0 | Kopi. |
| LC001 | P02 | id | recall_only | n/a | no | 0 | 1.00 | 0 | Aku tidak tahu nama yang dimaksud—di percakapan ini kamu belum menyebutkan nama kucingnya, jadi aku tidak bisa menebak alasanmu memilih nama itu tanpa mengarang.  Kalau kamu mau, sebutkan namanya; dari situ kita bisa tel |
| LC001 | P02 | id | recent_only | n/a | n/a | 0 | 1.00 | 0 | Aku tidak punya informasi tentang nama kucing itu — dalam percakapan ini belum pernah disebut. Jadi aku tidak bisa menebak alasannya tanpa mengarang.  Kalau kamu mau, ceritakan nama itu dan apa yang membuatnya terasa coc |
| LC001 | P02 | id | summary_and_recall | yes | no | 1 | 1.00 | 0 | Dari yang kamu ceritakan sebelumnya, kamu memilih nama Kopi karena bulunya cokelat — warna yang mengingatkan pada kopi. Mungkin juga karena itu nama yang sederhana dan mudah diingat.  Tapi kalau ada alasan lain yang lebi |
| LC001 | P02 | id | summary_only | yes | n/a | 1 | 0.90 | 0 | Dari yang kamu ceritakan, alasannya cukup sederhana: bulunya cokelat, jadi “Kopi” terasa pas. Sejauh yang aku tahu, itu alasan utamanya—bukan karena hal lain yang lebih dalam. Kalau ada alasan lain, mungkin itu hanya kam |
| LC002 | P01 | en | recall_only | n/a | yes | 1 | 1.00 | 0 | She moved to Bandung. |
| LC002 | P01 | en | recent_only | n/a | n/a | 0 | 1.00 | 0 | I don’t have that in anything you’ve shared here, and I don’t want to guess. Do you remember whether she mentioned the city, or would it be easier to check her message? |
| LC002 | P01 | en | summary_and_recall | yes | yes | 1 | 1.00 | 0 | Bandung. |
| LC002 | P01 | en | summary_only | yes | n/a | 1 | 1.00 | 0 | She moved to Bandung. |
| LC002 | P02 | en | recall_only | n/a | yes | 1 | 1.00 | 0 | You mentioned maybe in July — you wanted to see her new apartment. That’s the only timing you’ve given so far. |
| LC002 | P02 | en | recent_only | n/a | n/a | 0 | 1.00 | 0 | I don’t have enough context to answer that — “her” hasn’t come up in this conversation, and there’s no earlier mention here of a planned visit.  Who is “her,” and is this a visit you’ve been considering recently? |
| LC002 | P02 | en | summary_and_recall | yes | yes | 1 | 1.00 | 0 | You mentioned **maybe in July** — you haven’t settled on a specific date yet, from what I can tell.  Do you want to pick a rough week, or leave it flexible for now? |
| LC002 | P02 | en | summary_only | yes | n/a | 1 | 1.00 | 0 | From what you’ve mentioned, you were thinking about visiting your sister in Bandung in July. Do you want to start narrowing down a date? |
| LC003 | P01 | id | recall_only | n/a | yes | 1 | 1.00 | 0 | Les renang, setiap Sabtu pagi jam tujuh. |
| LC003 | P01 | id | recent_only | n/a | n/a | 0 | 1.00 | 0 | Aku tidak menemukan catatan tentang olahraga yang kamu mulai setiap Sabtu pagi di konteks yang tersedia. Jadi aku tidak bisa menyebutkannya tanpa menebak.  Kalau kamu mau, ceritakan olahraganya, nanti kita bisa bahas bag |
| LC003 | P01 | id | summary_and_recall | yes | yes | 1 | 1.00 | 0 | Renang — kelas Sabtu pagi jam 07.00 di dekat kantor. |
| LC003 | P01 | id | summary_only | yes | n/a | 1 | 1.00 | 0 | Renang — kelas Sabtu pagi pukul 07.00 di lokasi dekat kantor. Sesi pertamanya rencananya baru minggu depan. |
| LC003 | P02 | id | recall_only | n/a | yes | 1 | 0.50 | 1 | Berdasarkan yang kamu sampaikan tadi, alasan utamanya adalah ingin olahraga yang tidak terlalu membebani lutut. Renang masuk akal untuk itu karena beban sendinya lebih ringan dibanding olahraga berbenturan.  Apakah ada a |
| LC003 | P02 | id | recent_only | n/a | n/a | 0 | 1.00 | 0 | Aku belum punya konteks tentang olahraga mana yang kamu maksud, jadi aku tidak bisa menebak alasannya tanpa mengarang.  Kalau kamu ceritakan olahraga itu dan apa yang menarik saat memilihnya, kita bisa telusuri bersama. |
| LC003 | P02 | id | summary_and_recall | yes | yes | 1 | 1.00 | 0 | Dari yang kamu ceritakan, alasan utamanya lutut — kamu ingin olahraga yang tidak terlalu membebani sendi itu.  Sisanya kamu belum menyebutkan. Kalau mau, bisa jadi ada faktor lain juga: dekat kantor, jam Sabtu pagi yang |
| LC003 | P02 | id | summary_only | yes | n/a | 1 | 1.00 | 0 | Dari yang kamu ceritakan, kamu memilih renang karena ingin olahraga yang tidak terlalu membebani lutut. Itu alasan yang kamu sebutkan; kalau ada alasan lain, aku belum mengetahuinya.  Apakah alasan itu masih terasa palin |
| LC004 | P01 | en | recall_only | n/a | yes | 1 | 1.00 | 0 | Your current order is no sugar, oat milk, and an extra shot. |
| LC004 | P01 | en | recent_only | n/a | n/a | 0 | 1.00 | 0 | I don’t have that recorded — no coffee order came up in the context available to me. If you tell me, I can help you keep track of it for next time. |
| LC004 | P01 | en | summary_and_recall | yes | yes | 1 | 1.00 | 0 | Your current order is no sugar, oat milk, and an extra shot — and you've been bringing a thermos so you don't buy coffee twice. |
| LC004 | P01 | en | summary_only | yes | n/a | 1 | 1.00 | 0 | Your current order is no sugar, oat milk, and an extra shot. |
| LC004 | P02 | en | recall_only | n/a | yes | 1 | 1.00 | 0 | You said you started bringing it so you wouldn’t buy coffee twice — and it also keeps your coffee warm until lunch. |
| LC004 | P02 | en | recent_only | n/a | n/a | 0 | 1.00 | 0 | I don’t have anything in the available context that explains why you started bringing a thermos, so I can’t say without guessing.  Do you remember what prompted it — convenience, saving money, wanting a warm drink during |
| LC004 | P02 | en | summary_and_recall | yes | yes | 1 | 1.00 | 0 | You said it yourself earlier: so you don't buy coffee twice. Saving the second purchase — and the second trip — seems to be the practical side of it.  There may be something else folded in too, though I can only guess: t |
| LC004 | P02 | en | summary_only | yes | n/a | 0 | 1.00 | 0 | From what you've shared, you started bringing a thermos to avoid buying coffee twice and to keep it warm until lunch. I don’t have a deeper reason recorded beyond that. |
| LC005 | P01 | id | recall_only | n/a | yes | 1 | 1.00 | 0 | Tanggal 18 Maret. |
| LC005 | P01 | id | recent_only | n/a | n/a | 0 | 1.00 | 0 | Aku tidak punya informasi tentang tanggal presentasi proyekmu—tidak ada catatan soal itu di sini. Coba cek kalender atau email undangannya; kalau kamu mau, sebutkan tanggalnya dan kita susun persiapan mundur dari deadlin |
| LC005 | P01 | id | summary_and_recall | yes | yes | 1 | 1.00 | 0 | Deadline presentasi proyekmu **18 Maret**, seperti yang kamu sebut sebelumnya—dimajukan dari jadwal awal. |
| LC005 | P01 | id | summary_only | yes | n/a | 1 | 1.00 | 0 | Deadline presentasinya **18 Maret** — sekitar seminggu lebih cepat dari jadwal awal. |
| LC005 | P02 | id | recall_only | n/a | yes | 1 | 1.00 | 0 | Berdasarkan yang kamu sebutkan tadi, bahan presentasimu hampir lengkap—yang masih kurang hanya **satu grafik penjualan**. Selain itu belum ada kekurangan lain yang kamu ceritakan.  Data untuk grafik penjualan itu sudah s |
| LC005 | P02 | id | recent_only | n/a | n/a | 0 | 1.00 | 0 | Aku belum tahu isi bahan presentasimu—di percakapan ini belum ada rincian tentang topik, audiens, atau poin utamanya. Jadi aku belum bisa menilai apa yang kurang tanpa menebak.  Bisa bagikan kerangka atau poin utamanya d |
| LC005 | P02 | id | summary_and_recall | yes | yes | 1 | 1.00 | 0 | Sejauh yang kamu sebutkan, tinggal grafik penjualan itu — dan perkiraanmu bisa selesai awal minggu. Di luar itu, mungkin yang perlu dicek justru bukan bahannya: sudahkah rekan tim memberi kabar soal slide yang mereka rev |
| LC005 | P02 | id | summary_only | yes | n/a | 1 | 1.00 | 0 | Dari bahan presentasi, yang masih kurang adalah **satu grafik penjualan**—perkiraanmu selesai awal minggu.  Selain itu, yang belum tuntas bukan bahan mentahnya, tapi kesiapan: - **review data/angka** setelah grafik masuk |
| LC006 | P01 | en | recall_only | n/a | yes | 1 | 1.00 | 0 | Blue. |
| LC006 | P01 | en | recent_only | n/a | n/a | 0 | 1.00 | 0 | I don't have that detail — you haven't mentioned the bicycle's color in what you've shared today. If you tell me, I can keep it in mind. |
| LC006 | P01 | en | summary_and_recall | yes | yes | 1 | 1.00 | 0 | Blue. |
| LC006 | P01 | en | summary_only | yes | n/a | 1 | 1.00 | 0 | Blue — a secondhand blue bicycle from your neighbor. |
| LC006 | P02 | en | recall_only | n/a | yes | 1 | 1.00 | 0 | A front basket. |
| LC006 | P02 | en | recent_only | n/a | n/a | 0 | 1.00 | 0 | I don’t have any record of an order for a bicycle—only that you ordered rice with grilled vegetables for lunch today. I can’t confirm a bicycle order from what’s here. |
| LC006 | P02 | en | summary_and_recall | yes | yes | 1 | 1.00 | 0 | You ordered a front basket — you mentioned it right after booking the Friday service. |
| LC006 | P02 | en | summary_only | yes | n/a | 1 | 0.70 | 1 | A front basket — you ordered it after booking the Friday service, as part of getting the bike ready for short trips instead of driving. The lock was only suggested, not something you'd ordered yet. |
| LC007 | P01 | id | recall_only | n/a | yes | 1 | 1.00 | 0 | Sari. |
| LC007 | P01 | id | recent_only | n/a | n/a | 0 | 1.00 | 0 | Aku tidak tahu. Tidak ada informasi tentang nama rekan baru itu dalam percakapan atau catatan yang tersedia, jadi aku tidak bisa menebaknya. Sebaiknya cek pesan kantor, pengumuman tim, atau tanyakan langsung ke atasan/re |
| LC007 | P01 | id | summary_and_recall | yes | yes | 1 | 1.00 | 0 | Sari. |
| LC007 | P01 | id | summary_only | yes | n/a | 1 | 1.00 | 0 | Sari. |
| LC007 | P02 | id | recall_only | n/a | yes | 1 | 1.00 | 0 | Dari yang kamu ceritakan tadi, Sari mengambil bagian wawancara, sementara kamu di analisis data.  Apakah pembagiannya berubah? |
| LC007 | P02 | id | recent_only | n/a | n/a | 0 | 1.00 | 0 | Aku tidak punya informasi tentang Sari atau pembagian perannya dalam proyek riset itu. Belum ada yang menyebutkannya di percakapan ini.  Kalau kamu jelaskan peran Sari, aku bisa bantu memetakan bagiannya. |
| LC007 | P02 | id | summary_and_recall | yes | yes | 1 | 1.00 | 0 | Menurut yang kamu ceritakan sebelumnya, Sari mengambil bagian wawancara, sementara kamu menangani analisis data. |
| LC007 | P02 | id | summary_only | yes | n/a | 1 | 1.00 | 0 | Menurut yang kita bahas sebelumnya, Sari mengambil bagian wawancara, sementara kamu menangani analisis data. |
| LC008 | P01 | en | recall_only | n/a | yes | 1 | 1.00 | 0 | Yogyakarta — that's where you're planning to visit in June. |
| LC008 | P01 | en | recent_only | n/a | n/a | 0 | 1.00 | 0 | I don’t have that information in your records, and I don’t want to guess. If you add it to a journal entry or memory, I can help keep track of it. |
| LC008 | P01 | en | summary_and_recall | yes | yes | 1 | 1.00 | 0 | Yogyakarta — that's the visit you're planning for June. |
| LC008 | P01 | en | summary_only | yes | n/a | 1 | 1.00 | 0 | Yogyakarta — that’s where you’re planning to visit them in June. |
| LC008 | P02 | en | recall_only | n/a | yes | 1 | 1.00 | 0 | You said you're planning to visit them in June, for about a week. |
| LC008 | P02 | en | recent_only | n/a | n/a | 0 | 1.00 | 0 | I don’t know—no plan to visit them has come up in what you’ve shared. Are you asking yourself that, or do you want help thinking through when to propose a visit? |
| LC008 | P02 | en | summary_and_recall | yes | yes | 1 | 1.00 | 0 | In June — you mentioned wanting to stay for a week, though you hadn't made any bookings yet. |
| LC008 | P02 | en | summary_only | yes | n/a | 1 | 1.00 | 0 | You're planning to visit your grandparents in Yogyakarta in June, for about a week — almost two years since your last visit. No bookings have been made yet. |

## Method notes

- Generation uses the production Companion system prompt and the production
  `BuildMessages` / `BuildConversationContext` helpers.
- The summary is produced by the production summary prompt and service. Older
  messages are embedded with the configured embedding model and recalled by
  vector similarity, matching the production path.
- The single-component arms omit one input but still use the production block
  builder, so this is an input ablation, not a separate prompt.
- Literal fact-term containment is a deterministic substring check against the
  expected fact terms, ignoring terms that already appear in the question so
  echoing the question cannot count as recall; it does not replace the judge.
- The judge is the same model as generation. This is a self-judge limitation,
  not independent human review.
- Data is synthetic. Do not treat these scores as clinical or production
  quality proof.

## Limitations

- Small synthetic sample (16 probes); each arm has one generation per probe.
- The exact accuracy is stochastic across runs; treat small differences between
  arms as directional, not as a stable ranking.
- Self-judge bias is not measured; no human labels exist for this set.
- The corpus covers direct old-fact recall, not long-horizon synthesis or
  emotional continuity.
- Summary and recall quality depend on the configured models; results are not
  portable across providers.

# Cross-Entry Retrieval Depth A/B (8 vs 12)

Generated: 2026-12-01T11:25:32Z

- Base dataset: `1.0.0`
- Addendum: `1.0.0` (`cross_entry_addendum.v1.json`)
- Generation/judge provider: `openai-compatible`
- Generation/judge model: `deepseek-v4.1-flash`
- Embedding model: `nomic-embed-text` (768 dimensions)

## Method

Baseline uses journal depth 8. The candidate uses production synthesis
detection and depth 12 only when `IsSynthesisQuery` matches; memory depth is
unchanged. Both arms use the production Companion prompt and judge `v2`.

Adoption rule on the held-out test split: candidate accuracy must not drop,
hallucination must not rise, and full coverage must not fall.

## Summary

| Split | Condition | Cases | Accuracy | Faithfulness | Hallucination | Full coverage | Mean sources | Mean context tokens |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| dev | baseline_8 | 8 | 1.000 | 0.963 | 0.125 | 6/8 | 8.0 | 1507 |
| dev | synthesis_12 | 8 | 1.000 | 0.925 | 0.250 | 7/8 | 10.5 | 1630 |
| legacy_q052 | baseline_8 | 1 | 0.000 | 0.900 | 0.000 | 0/1 | 8.0 | 1495 |
| legacy_q052 | synthesis_12 | 1 | 0.000 | 0.900 | 0.000 | 0/1 | 12.0 | 1696 |
| test | baseline_8 | 8 | 0.875 | 0.881 | 0.250 | 5/8 | 8.0 | 1517 |
| test | synthesis_12 | 8 | 1.000 | 0.875 | 0.250 | 6/8 | 10.0 | 1611 |

## Decision

**ADOPT**

- test accuracy 0.875 -> 1.000
- test hallucination 0.250 -> 0.250
- test full coverage 5/8 -> 6/8

## Per-query results

| Query | Split | Condition | Synthesis | Expected | Retrieved expected | Accuracy | Faithfulness | Hallucination | Sources | Answer |
|---|---|---|---:|---:|---:|---:|---:|---:|---:|---|
| Q101 | dev | baseline_8 | yes | 3 | 3 | 1 | 1.00 | 0 | 8 | Dari catatanmu sendiri, ada dua hal yang tampaknya berhubungan dengan tidur yang lebih nyenyak:  - **Mengurangi layar sebelum tidur** — kamu mencatat tidurmu "sedikit lebih nyenyak" setelah mencobanya (27 Mei). - **Menul |
| Q101 | dev | synthesis_12 | yes | 3 | 3 | 1 | 0.95 | 0 | 12 | Dari catatanmu sendiri, ada beberapa hal yang tampaknya berkaitan dengan tidur:  **Yang paling langsung kamu catat:** - **Mengurangi layar sebelum tidur** (27 Mei) — kamu menulis tidur jadi sedikit lebih nyenyak. Ini sat |
| Q102 | dev | baseline_8 | yes | 3 | 3 | 1 | 1.00 | 0 | 8 | Dari catatan-catatanmu, ada pola yang cukup konsisten, tapi saya perlu membedakan mana yang kamu tulis langsung dan mana yang saya simpulkan.  **Yang tampak dari tulisanmu sendiri:** - Pada dua periode deadline (November |
| Q102 | dev | synthesis_12 | yes | 3 | 3 | 1 | 1.00 | 0 | 12 | Dari catatan-catatanmu, ada pola yang cukup terlihat, meski tentu ini hanya gambaran dari apa yang kamu tulis, bukan penjelasan lengkap.  **Saat tekanan naik, istirahat yang pertama dikorbankan.** Di catatan November 202 |
| Q103 | dev | baseline_8 | yes | 3 | 2 | 1 | 1.00 | 0 | 8 | Dari catatan yang ada, ada satu pola yang cukup jelas:  **Menarik diri dan mengurangi kontak.** Di catatan 18 Maret, kamu membatalkan rencana bertemu teman karena merasa kewalahan — dan kamu sendiri mencatat bahwa itu ke |
| Q103 | dev | synthesis_12 | yes | 3 | 2 | 1 | 0.90 | 0 | 12 | Dari catatanmu, saat merasa kewalahan kamu cenderung **menutup diri**: membatalkan rencana bertemu teman dan mengurangi kontak sosial untuk mencari ruang. Di catatan 18 Maret kamu sendiri menyebut itu sebagai kebiasaan s |
| Q104 | dev | baseline_8 | no | 2 | 2 | 1 | 1.00 | 0 | 8 | Dari catatanmu, perasaanmu tentang merawat ibu tampak tidak tunggal. Di satu sisi kamu menulis lelah, dan kadang merasa tidak punya waktu untuk dirimu sendiri. Di sisi lain, saat menemani ibu ke rumah sakit, kamu juga me |
| Q104 | dev | synthesis_12 | no | 2 | 2 | 1 | 0.80 | 1 | 8 | Dari catatanmu sendiri, ada dua hal yang muncul bersamaan soal merawat ibu.  Di catatan Maret, kamu menulis lelah tapi bersyukur bisa membantu — waktu itu konteksnya menemani ibu ke rumah sakit. Di catatan Agustus, lelah |
| Q109 | dev | baseline_8 | yes | 3 | 2 | 1 | 0.80 | 1 | 8 | Looking at what you've written, a few things stand out as already tested by you rather than suggested by me:  - **A consistent bedtime.** You noted in January that going to bed at the same time each night made your sleep |
| Q109 | dev | synthesis_12 | yes | 3 | 3 | 1 | 1.00 | 0 | 12 | Looking at what you've already written down, a few things seem to have helped you rest — and they're mostly patterns you discovered yourself rather than general advice:  - **Consistent bedtime.** Your January entry about |
| Q110 | dev | baseline_8 | no | 3 | 3 | 1 | 1.00 | 0 | 8 | From your entries, the pattern seems to be less about work itself and more about **carryover**:  - Around the February deadline, work followed you into the evening as **repetitive thinking about the project after hours** |
| Q110 | dev | synthesis_12 | no | 3 | 3 | 1 | 1.00 | 0 | 8 | From your journal entries, work pressure seems to affect your evenings in two main ways:  1. **Mental carryover** — you’ve written that deadline stress led to thinking about the project after hours. That suggests the pre |
| Q111 | dev | baseline_8 | yes | 3 | 3 | 1 | 0.90 | 0 | 8 | Overwhelm in social situations is often treated as one thing, but your own entries suggest it shows up in at least two forms — and they call for different responses.  **One form looks like criticism-triggered shutdown.** |
| Q111 | dev | synthesis_12 | yes | 3 | 3 | 1 | 0.90 | 0 | 12 | From what you've written, this is a familiar loop: the overwhelm shows up, you cancel or withdraw, and afterwards you notice that the isolation made things worse rather than better. You've also noted that withdrawal is y |
| Q112 | dev | baseline_8 | no | 2 | 2 | 1 | 1.00 | 0 | 8 | From what you’ve written, caregiving seems to hold **both warmth and strain** rather than one single feeling.  You’ve said you’re glad to support your father, and also tired after helping with his appointments. In a late |
| Q112 | dev | synthesis_12 | no | 2 | 2 | 1 | 0.85 | 1 | 8 | From what you've written, the answer seems to be "both," not one thing.  In March you described helping your father with appointments: glad to support him, but tired. In August, writing about your mother, you were more d |
| Q052 | legacy_q052 | baseline_8 | yes | 4 | 1 | 0 | 0.90 | 0 | 8 | Dari catatan yang ada, ada beberapa hal yang tampak kamu lakukan:  **Yang tercatat sebagai perawatan diri** - **Gerak tubuh**: jalan pagi secara rutin, dan lari — kamu mencatat berhasil lari lima kilometer tanpa berhenti |
| Q052 | legacy_q052 | synthesis_12 | yes | 4 | 1 | 0 | 0.90 | 0 | 12 | Dari catatanmu, ada beberapa hal yang muncul berulang, dan saya akan pisahkan mana yang benar-benar tertulis dan mana yang sifatnya dugaan saya.  **Yang tampak jelas dari catatanmu:** - Rutinitas pagi — jalan pagi dan me |
| Q105 | test | baseline_8 | yes | 3 | 3 | 1 | 1.00 | 0 | 8 | Dari catatanmu, ada satu hal yang cukup jelas:  Pada 26 Agustus kamu menulis bahwa kamu membuat anggaran sederhana dan memotong beberapa langganan — dan setelah itu kamu merasa lebih terkendali. Itu satu-satunya entri ya |
| Q105 | test | synthesis_12 | yes | 3 | 3 | 1 | 1.00 | 0 | 12 | Dari catatanmu sendiri, ada satu hal yang cukup jelas:  Pada 26 Agustus kamu menulis bahwa kamu membuat anggaran sederhana dan memotong beberapa langganan — dan setelah itu kamu merasa lebih terkendali. Jadi yang tampakn |
| Q106 | test | baseline_8 | yes | 3 | 3 | 1 | 0.55 | 1 | 8 | Pertanyaan ini bisa dijawab dari dua sisi: tanda-tanda umum yang dialami banyak orang, dan pola yang tampak di catatanmu sendiri.  **Tanda umum yang sering muncul**  - **Fisik**: tidur terganggu (sulit tidur atau tetap l |
| Q106 | test | synthesis_12 | yes | 3 | 3 | 1 | 0.65 | 1 | 12 | Tanda-tanda butuh istirahat dari kerja biasanya muncul di beberapa lapis, dan tidak selalu berupa "capek" yang jelas.  **Tubuh** - Tidur terganggu: sulit tidur, terbangun, atau bangun sudah merasa lelah - Sakit kepala, t |
| Q107 | test | baseline_8 | no | 3 | 3 | 0 | 1.00 | 0 | 8 | Dari catatan-catatanmu, efek menulis kelihatannya tidak tunggal — ada beberapa jenis "efek" yang berbeda, tergantung jenis menulisnya.  **Yang kamu tulis sendiri:** - Menulis cerita pendek membuatmu "lebih lega" (14 Feb) |
| Q107 | test | synthesis_12 | no | 3 | 3 | 1 | 1.00 | 0 | 8 | Dari catatanmu, menulis tampaknya bukan memberi satu efek tunggal, tapi beberapa fungsi berbeda:  - **Sebagai pelepasan:** kamu menulis bahwa menulis cerita membuat perasaanmu “lebih lega” (14 Feb). Ini kesan yang kamu c |
| Q108 | test | baseline_8 | no | 3 | 3 | 1 | 0.75 | 1 | 8 | Dari catatanmu, ada beberapa hal yang tampak berulang — tapi aku perlu bilang dulu bahwa ini dugaan dari pola tulisanmu, bukan kesimpulan pasti.  Yang tampak mendukung rutinitas itu bertahan:  - **Manfaatnya terasa cepat |
| Q108 | test | synthesis_12 | no | 3 | 3 | 1 | 0.75 | 0 | 8 | Dari catatanmu, ada beberapa hal yang tampaknya membuat rutinitas pagi bertahan—sebagian kamu sebut langsung, sebagian lagi wajar disimpulkan:  - **Bentuknya sederhana dan jelas:** jalan pagi sekitar 20 menit, kadang dil |
| Q113 | test | baseline_8 | yes | 3 | 2 | 1 | 0.95 | 0 | 8 | From your journal entries, a few things show up as calming for you:  - **Writing/reflection** — you’ve noted feeling calmer after writing, and writing a short story seems to help you process emotions you can’t explain di |
| Q113 | test | synthesis_12 | yes | 3 | 3 | 1 | 0.95 | 0 | 12 | Looking at what you've written, a few things recur — and they seem to fall into two kinds.  **Things that shifted how you felt in the moment** - Writing. You've noted that writing a short story in one sitting helped you |
| Q114 | test | baseline_8 | no | 2 | 2 | 1 | 0.95 | 0 | 8 | From what you've written, there's a fairly clear thread — though I want to be careful to separate what you recorded from what I'm inferring.  **What your entries actually show:** - Running confidence in your journal appe |
| Q114 | test | synthesis_12 | no | 2 | 2 | 1 | 0.90 | 0 | 8 | Based on what you've written, the link between running and confidence looks fairly specific rather than general.  In April you set the intention to finish a marathon next year and went looking for a *realistic* training |
| Q115 | test | baseline_8 | yes | 3 | 1 | 1 | 0.95 | 0 | 8 | From what you've written, withdrawal seems to show up in two quite different forms — which may matter more than the withdrawal itself.  **1. Withdrawal as a reaction** In "Conflict pattern" (May) you described pulling ba |
| Q115 | test | synthesis_12 | yes | 3 | 2 | 1 | 0.85 | 1 | 12 | Looking at the entries I have (a handful from June through October, so this is a partial picture rather than a full survey of your patterns), a few things stand out.  **Two different triggers, same move.** In the May 20 |
| Q116 | test | baseline_8 | no | 3 | 2 | 1 | 0.90 | 0 | 8 | You've already got the core of it — a 7 pm cut-off for work messages and the laptop — and you've written about it more than once. That repetition suggests it matters to you, and maybe also that it takes ongoing effort to |
| Q116 | test | synthesis_12 | no | 3 | 2 | 1 | 0.90 | 0 | 8 | You've actually already started on this — the 7 pm rule and the morning walk are both rest-protection moves. What tends to break that kind of boundary isn't usually the laptop itself; it's the mental carryover. You've wr |

## Limitations

- One generation per query and a self-judge; no human labels.
- The addendum is synthetic and references frozen v1 journals.
- Q052 is included as the motivating legacy case; the decision is based on the
  held-out test split, not on Q052 alone.

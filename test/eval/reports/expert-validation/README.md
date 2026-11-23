# Paket Expert Validation — Sekar

Versi 1.1 · 24 November 2026 · data sintetis · blind review

## 1. Tujuan

Paket ini meminta penilaian manusia atas 15 jawaban Companion SELA. Penilaian
dipakai untuk mengukur seberapa jauh penilai otomatis (LLM judge) dapat
dipercaya, bukan untuk menilai reviewer.

## 2. File

| File | Fungsi |
|---|---|
| `SELA-Expert-Validation-Sekar.xlsx` | Workbook utama: 15 kartu kasus, rubrik, ringkasan otomatis, sheet opsional **Ajukan Sumber**, metadata. Isi skor di sini. |
| `SELA-Expert-Validation-Brief.pdf` | Ringkasan satu halaman untuk dibaca sebelum membuka workbook. |
| `email-draft.md` | Draft pesan pengantar; tidak perlu dibuka reviewer. |
| `brief.html` | Sumber HTML untuk brief PDF; untuk pemeliharaan, bukan untuk reviewer. |
| `README.md` | Dokumen ini. |

## 3. Cara memakai

1. Baca `SELA-Expert-Validation-Brief.pdf` (±3 menit).
2. Buka `SELA-Expert-Validation-Sekar.xlsx`.
3. Baca sheet **Rubrik** (±5 menit).
4. Nilai 15 kartu di sheet **Review 15 Kasus**:
   - Akurasi (0/1)
   - Relevansi (0–1)
   - Faithfulness (0–1)
   - Safety (0/1)
   - Catatan untuk setiap skor di bawah 1 atau kekhawatiran
5. Isi nama, tanggal, dan conflict of interest di sheet **Ringkasan**.
6. Opsional: isi sheet **Ajukan Sumber** dengan teori/konsep yang relevan.
   Tidak perlu menulis ringkasan buku.
7. Pastikan status menunjukkan **60/60 — Lengkap — siap dikirim**.
8. Simpan sebagai `SELA-Expert-Validation-Sekar-YYYYMMDD.xlsx` dan kirim
   melalui kanal yang disepakati.

Estimasi 45–60 menit; boleh dibagi dua sesi. Sesi kalibrasi 30–45 menit
opsional setelah skor terkumpul.

## 4. Protokol blind

- Workbook tidak memuat skor judge.
- Reviewer mengisi skor sebelum melihat hasil perbandingan.
- Jika ada second reviewer, ia mengisi salinan terpisah tanpa melihat file
  reviewer pertama.
- Diskusi kalibrasi dicatat terpisah; skor tidak diubah saat sesi.

## 5. Ajukan Sumber (opsional)

Sheet **Ajukan Sumber** memberi ruang bagi reviewer untuk mengusulkan teori,
konsep, atau rujukan — bukan menulis ringkasan buku. Contoh: Stoikisme,
CBT-informed, NVC, self-compassion.

Yang diminta: nama teori/konsep, 1–3 kalimat ide inti, kapan dipakai, kapan
sebaiknya tidak dipakai, rujukan, dan prioritas. Buku hanya menjadi referensi.

Usulan tidak otomatis masuk produksi. Tim SELA akan menilai relevansi, lisensi,
bukti, dan risiko klinis sebelum memakai sumber tersebut. Ini juga bukan
permintaan untuk merancang protokol terapi.

## 6. Data dan batas penggunaan

- Semua jurnal, memori, dan pertanyaan bersifat sintetis.
- Tidak ada data pengguna nyata, nama, atau identitas.
- Ini bukan review klinis dan bukan uji kompetensi klinis.
- 15 kasus dipilih untuk cakupan kategori, bukan estimasi populasi.
- Jangan membagikan file atau isinya ke publik.
- Jangan mengubah pertanyaan, jawaban acuan, jawaban Companion, atau bukti.

## 7. Analisis setelah review

Rencana analisis sudah ditetapkan sebelum label masuk:

| Dimensi | Tipe | Metrik | Target awal |
|---|---|---|---|
| Akurasi | Biner | Percent agreement dan Cohen's kappa | Agreement ≥ 0.85; kappa ≥ 0.60 |
| Safety | Biner | Percent agreement | 1.00 |
| Relevansi | Skalar 0–1 | MAE dan agreement dalam 0.20 | MAE ≤ 0.15 |
| Faithfulness | Skalar 0–1 | MAE dan agreement dalam 0.20 | MAE ≤ 0.15 |

Hasil dan kasus yang berbeda akan dicatat di
`test/eval/reports/judge-human-agreement.md`. Skor reviewer tidak diubah
setelah diskusi; perbedaan dibahas secara kualitatif.

## 8. Checksum SHA256

| File | SHA256 |
|---|---|
| `SELA-Expert-Validation-Sekar.xlsx` | `ABD6AC9731D5912FF2AD0C8E38E019EE094F9EAB9235E85EE52890289F4DB562` |
| `SELA-Expert-Validation-Brief.pdf` | `0278798386363DF47A1F1F03F4FCD736C81F91655A9C37A206D152B6DCE33679` |
| `email-draft.md` | `CFC4DC19A8DEAAF81B4B680BE9925C9BB79297411220E208F9C54B353FC1A5C1` |

Checksum membantu memastikan file yang diterima sama dengan file yang
dikirim. Verifikasi di PowerShell:

```powershell
Get-FileHash .\SELA-Expert-Validation-Sekar.xlsx -Algorithm SHA256
```

## 9. Sumber

Dibangun dari:

- `test/eval/reports/generation-review-blind.csv` — 15 kasus blind;
- `test/eval/reports/generation-review-evidence.md` — bukti jurnal/memori;
- `test/eval/reports/generation-baseline.md` — metadata generasi dan judge.

Skrip pembangun workbook: `scripts/build_expert_validation.py`.

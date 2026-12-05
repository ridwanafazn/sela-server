# Theme naming: one subject split into several themes

Synthetic entries only.

## Problem

On a phone on 2026-12-05, three guitar entries became "Latihan gitar" (2) and
"Bermain gitar" (1); in an earlier run they also got "Perawatan gitar". When
themes are allowed, the worker's four consumers read entries at the same time,
so none sees the names the others choose.

## Pass bars (written before any run of this round, 2026-12-05)

Modes: `daily` (one at a time, oldest first), `backfill4` (newest first, four at
once: production today), `backfill1` (newest first, one at a time), `small`
(one subject's entries alone, one at a time, nothing known).

"One name" means a theme name that every entry of the subject carries.

| Check | Bar |
|---|---|
| Development sets (`theme_naming_dev3`, `dev5`): guitar has one name | every run, `daily` and `backfill1`, 5 runs |
| Held-out 3 (`../theme_holdout3.v1.json`): subjects with one name, of 10 | at least 8 in each of `daily`, `backfill1`, `small`, counted over 3 runs (24 of 30) |
| Held-out 3: the two groups of a `distinct_groups` pair share a name | 0 |
| Held-out 3: whole-area name (Pekerjaan, Kerja, Kuliah, Hubungan, Kesehatan, Hobi, Olahraga, Kendaraan, Hewan, Peliharaan, Bahasa, Kerajinan) | 0 |
| Held-out 3: entry without a subject | no theme |
| Failed or unparsable calls | 0 |
| Original set, held-out 1 and 2, `daily` and `backfill1` | every round-3 bar in `theme-extraction-v1.md`, unchanged |

Rules:

- Held-out 3 is run once, with the final setup. Nothing is tuned after it.
- A prompt change is made only if the code change alone misses the development
  bar. The smaller change wins.
- If splitting improves but merging gets worse, stop and report the trade-off.

## Change under test

Turning themes on now adds one `theme.backfill` job that reads up to 30 entries
without a theme, newest first, one at a time, so each sees the names chosen
before it. Day-to-day extraction and the prompt (`theme_extraction/v1`) are
unchanged. In the evaluation, `backfill1` stands for the new behaviour and
`backfill4` for the old one. The eval calls `ProcessJournal` in that order; it
does not run `ProcessBacklog` or the worker.

Model: `deepseek/deepseek-v4.1-flash-1017` on OpenRouter, the VPS setting.

## Development sets (before the held-out run)

Runs with one name for the subject, of 5.

| Set | `daily` | `backfill1` (new) | `backfill4` (old) |
|---|---|---|---|
| dev3, guitar | 5 | 5 | 0 |
| dev5, guitar | 5 | 5 | 2 |
| dev5, coffee stall (not a bar) | 5 | 0 | 0 |

The guitar bar passes with the code change alone, so the prompt was not changed.
The coffee stall miss is a dropped tag: read newest first, "Kedai sepi ... main
gitar" is tagged only "Gitar".

## Results: not a pass

**The held-out 3 bar is missed.**

| Mode, held-out 3, 3 runs | Subject-runs with one name, of 30 | Bar 24 |
|---|---|---|
| `daily` | 23 | Fail |
| `backfill1` (new) | 22 | Fail |
| `small` | 22 | Fail |
| `backfill4` (old) | 23 | not a bar |

Other held-out 3 bars pass: no name shared between distinct pairs, no whole-area
name, the entry without a subject stays empty, 0 failed calls of 321.

Three subjects split. `motor` and `jepang` split in every run of every mode,
`merajut` in some:

- motor: "Servis motor", "Ganti oli motor", "Cuci motor"
- jepang: "Kelas bahasa Jepang", "Drama Jepang"
- merajut: "Merajut", "Syal rajut"

`small` reads one subject alone, one at a time, and splits the same way. The
cause is that prompt v1 names the activity or object of one entry instead of the
lasting subject. Reading order does not cause it.

### What the code change does and does not do

- It stops entries read at the same time from each choosing their own name for
  one subject. That is what the phone showed and what the dev sets measure.
- It does not fix names that follow the detail.
- On held-out 3 old and new order score the same within run-to-run noise (23 and
  22), so there is **no evidence of a gain on unseen subjects**. Same-subject
  entries in that set are at least six apart, so they were never read together.
- Added after the held-out run, not a gate: the same entries ordered by subject
  (`../theme_holdout3_adjacent.v1.json`). Old order 24 of 30, new order 22 of
  30. Where the model's first choice of name is obvious ("Yoga", "Hamster"),
  reading together does no harm.
- Cost: reading 30 entries takes about 50 seconds at the mean call time of 1.7 s
  (longer when calls are slow), against roughly a quarter of that before.

### Original set, held-out 1 and 2

Every round-3 bar passes. Notes:

- `backfill1` reads only the 30 newest entries, so J018, J019 and most sleep,
  morning walk and partner entries are not in it. The recurring-subject bar is
  judged on `daily`: 4 of 5, with sleep failing at 2 of 4 (known).
- Held-out 1: 4 of 4 subjects, no cross-over, no-subject entry empty.
- Held-out 2: 3 of 4 in `daily`, 4 of 4 in `backfill1` (2 of 3 entries counts).
  The cake business still splits by product name. No cross-over.
- The anxiety entry T10 is now named "Kecemasan" or "Gangguan cemas" (round 3:
  "Psikolog"). It is flagged sensitive, so it is not stored by default.
- 0 failed calls of 150. Largest answer 971 tokens (cap 1500).

### Found in the added run

One call of 162 failed: empty completion, `finish_reason=length`. The backlog
job logs such an entry, skips it and completes, so the entry stays without a
theme until it is edited. The per-entry job already treated this as permanent.

## Code checks

- `go test ./...` with `-tags=integration` against a temporary Postgres: pass.
- `go test -race ./internal/... ./cmd/...` in a `golang:1.26.11` container: pass.
- End to end through a worker, once, on 2026-12-05 with image `c26034e` and the
  real model: one `theme.backfill` job, completed, three guitar entries all
  "Latihan gitar".

## Not covered

- Entries saved in a burst (offline sync, quick pasting) still go through
  per-entry jobs and can be read together. There is no per-user lock.
- Short synthetic Indonesian entries, written by one person.
- Held-out 3 is now used. A prompt change needs a new held-out set.

Raw answers: `theme-naming-*.json` in this folder.

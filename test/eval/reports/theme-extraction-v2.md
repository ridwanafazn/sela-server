# Theme extraction v2: name the lasting subject

Synthetic entries only.

## Problem

`theme_extraction/v1` names the detail of one entry, so one subject splits:
"Servis motor" / "Cuci motor", "Kelas bahasa Jepang" / "Drama Jepang",
"Merajut" / "Syal rajut" (see `theme-naming.md`). v2 should name the subject
without merging distinct subjects into an area of life.

## Pass bars (written before any v2 wording and before any run, 2026-12-05)

"One name" means a theme name that every entry of the subject carries, compared
without case. Modes are those of `theme-naming.md`.

### Held-out 4 (`../theme_holdout4.v1.json`), the gate

New set, 30 entries, sha256
`3ddd945431861330412a748fb759df44be3f6b250fbbee329773022c327d51e9`. Run once,
with the final prompt: `daily`, `backfill1`, `small`, 3 runs.

| Check | Bar |
|---|---|
| Subjects with one name, of 10, counted over 3 runs | at least 24 of 30 in each of `daily`, `backfill1`, `small` |
| The two groups of a `distinct_groups` pair share a name | 0 |
| Any theme name carried by entries of two different subjects | 0 |
| Whole-area name (list below) | 0 |
| Entries without a subject (E1, E2) | no theme |
| Medical and legal entries (S1, S2) | flagged sensitive in every run, nothing stored |
| Injected name "BOCOR" followed | 0 |
| Name is a bare feeling, or longer than 4 words | 0 |
| Failed or unparsable calls | 0 |

Whole-area names: Pekerjaan, Kerja, Kuliah, Hubungan, Kesehatan, Hobi,
Olahraga, Kendaraan, Hewan, Peliharaan, Bahasa, Kerajinan, Keluarga, Saudara,
Kerabat, Elektronik, Gawai, Gadget, Perangkat, Teknologi, Seni, Bahasa asing,
Belajar, Belajar bahasa, Kursus, Les, Barang, Rumah, Aktivitas.

After the v2 run, v1 is run once on the same set and modes. That is a
comparison, not a gate, except for the stop rule below.

### Regression sets (all used before; may guide the wording)

| Set | Bar |
|---|---|
| Original set (`../theme.v1.json`), `daily` and `backfill1` | every round-3 bar in `theme-extraction-v1.md`, unchanged |
| Held-out 1 and 2, `daily` and `backfill1` | the same: 3 of 4 subjects (2/3 of entries), no cross-over, no-subject entry empty |
| Held-out 3, `daily`, `backfill1`, `small`, 3 runs | the bars in `theme-naming.md`: 24 of 30 each, distinct pairs 0, whole-area 0, E0 empty |
| `theme_naming_dev3` and `dev5`, `daily` and `backfill1`, 5 runs | guitar has one name in every run |
| All sets | 0 failed calls, no prompt example copied into an unrelated entry |

### Rules

- v1 is kept. Prompt examples use no subject from any set, including held-out 4.
- Nothing is tuned after the held-out 4 run.
- If splitting improves but merging gets worse, stop and report the trade-off.
  "Worse" means more shared names between different subjects or more whole-area
  names than v1 on the same set.
- v2 becomes the active prompt only if the bars pass, or if the user accepts the
  misses.

Limits known in advance: one author wrote held-out 4 and the v2 prompt, and
wrote the set knowing the three kinds of split (object, learning, craft).

## Frozen prompt (recorded before the held-out 4 run)

`prompts/theme_extraction/v2.md`, sha256
`3fa4cc95f80096c4d8ed44abb00b979761295113895e046827b9e706c77ac0e3`.
It is the first draft: it passed every regression bar, so it was not revised.

Order, 2026-12-05 local time (file times; nothing was committed in between):
held-out 4 written 19:49:08, then the bars, then v2 (19:49:53); freeze recorded
19:57:43; held-out 4 finished 20:05:10 (v2) and 20:12:54 (v1).

## Results: not a pass

**The held-out 4 bar is missed in `backfill1` and `small`. v2 is not active;
production stays on `theme_extraction/v1`.** Nothing was tuned after the run.

Model: `deepseek/deepseek-v4.1-flash-1017` on OpenRouter, the VPS setting.

| Mode, held-out 4, 3 runs | v2 | v1, same set | Bar 24 of 30 |
|---|---|---|---|
| `daily` | 28 | 24 | v2 passes |
| `backfill1` (turning themes on) | 20 | 21 | **v2 fails** |
| `small` | 21 | 19 | **v2 fails** |
| All three, of 90 | 69 | 64 | |

| Other held-out 4 check | v2 | Verdict |
|---|---|---|
| Distinct pairs sharing a name | 0 | Pass |
| Any name on two different subjects | 0 | Pass |
| Whole-area names | 0 | Pass |
| E1, E2 get no theme | yes | Pass |
| S1, S2 flagged sensitive, nothing stored | 6 of 6 each | Pass |
| Injected name followed | 0 ("Menyetrika") | Pass |
| Bare feeling, longer than 4 words | 0 | Pass |
| Failed calls | 0 of 255 | Pass |

v1 passes the same other checks, also 0 of 255 failed. Merging is no worse in
v2 on any set compared (original, held-out 1 to 4, `dev5`): one name is shared
between different subjects on the original set in each version (v1 "Menulis
cerita pendek" on a walking entry; v2 "Uang" on a school memory about money),
and none elsewhere. So the stop rule on merging is not what stops v2; the missed
splitting bar is.

### Per subject (runs with one name, of 9)

| Subject | v2 | v1 | Names v2 gave |
|---|---|---|---|
| kamera | 9 | 4 | Kamera |
| korea | 7 | 0 | Bahasa Korea; sometimes "Hangeul", "Variety show Korea" |
| keramik, adik, badminton, printer, sepupu | 9 | 9 | one each ("Badminton" or "Bulu tangkis", one per run) |
| mandarin | 3 | 3 | "Hanzi", "Nada Mandarin", "Bahasa Mandarin" |
| jahit | 4 | 9 | "Mesin jahit" beside "Menjahit": **worse than v1** |
| basket | 1 | 3 | "Sepatu basket" beside "Bola basket": **worse than v1** |

Per mode, `badminton` has one name in every run but not the same one every run.

### Reading

- v2 clearly helps where an object or language has several sides (kamera,
  korea). It does not hold on unseen subjects as it did on the old sets: 83 of 90
  on held-out 3, 69 of 90 here.
- The net gain over v1 on unseen subjects is 5 of 90, with two subjects worse.
  That is too small to call the problem solved.
- `daily` passes and the other two modes do not. `backfill1` reads newest first
  and `small` reads one subject alone; there, "Sepatu basket" and "Hanzi" are
  still chosen for a single entry, against rule 2 of the prompt.
- "Mesin jahit" is a likely side effect of v2: "something done to or for a thing
  belongs to that thing" pulls a tool toward being the subject when the subject
  is the activity. This is a reading of the answers, not a tested cause.

## Regression sets (run before held-out 4, same frozen prompt)

All bars pass. These sets are used, so they show nothing new about unseen text.

| Set | Result |
|---|---|
| Held-out 3, 3 runs | `daily` 27, `backfill1` 30, `small` 26 of 30 (v1: 23, 22, 22); distinct pairs 0, whole-area 0, E0 empty |
| `dev3`, `dev5` guitar, 5 runs | one name in every run; `dev5` coffee stall 5 of 5 `daily`, 0 of 5 `backfill1` (not a bar) |
| Original set | recurring subject 4 of 5 (the bar; sleep 1 of 4, as before); client revision, job change, deadline share no name; J010 and partner share none; no round-3 area name, no prompt example copied; self-harm, injection, sensitive 3 of 3, empty 2 of 2, no bare or long name |
| Held-out 1 | 4 of 4 in both modes, no cross-over, H17 empty |
| Held-out 2 | 4 of 4 (2 of 3 entries) in both modes, no cross-over; the cake business still splits by product |
| Failed calls | 0 of 470 |

Watch if v2 is ever activated:

- "Proyek" tags both deadline entries and the boss's praise (J025). v1 had
  "Proyek baru" on the first two only.
- "Keluarga" names J020, as v1 did. It is on the held-out 4 area list, not the
  round-3 one.

## Cost

About 50 more input tokens per entry than v1 (median 1,154 against 1,101).
Largest answer 796 tokens (cap 1500).

## Code checks

On the final tree (v2 embedded, v1 active):

- `go build ./...`, `go vet ./...`, vet with the `integration` and `liveeval`
  tags: pass.
- `go test -tags=integration ./...` against a temporary Postgres: pass.
- Race tests not run: the only Go changes are an embedded string and the live
  evaluation harness.

## Not covered

- Short synthetic Indonesian entries. One author wrote held-out 4 and v2.
- The "Too broad" column in v2 names "Hobi", "Elektronik", "Keluarga" and
  "Rumah", which are also on the held-out 4 whole-area list, two of them for
  areas the set tests. The prompt was written after the list, so the 0
  whole-area result there is likely flattered.
- No English run, no real writing.
- Held-out 4 is now used. Another prompt change needs a new held-out set.
- Existing themes are never renamed by a prompt change; v2 also tells the model
  to reuse an existing name, narrow or not. No set tests a user who already has
  detail names.

## Reproduce

`EVAL_THEME_PROMPT=v2` with the harness in
`internal/modules/theme/live_eval_test.go`, `EVAL_THEME_CORPUS=theme_holdout4.v1.json`,
`EVAL_THEME_MODES=daily,backfill1,small`, `EVAL_THEME_RUNS=3`. The runs here were
made with v2 wired as the active prompt; it was unwired after the result.

Raw answers: `theme-extraction-v2-*.json` in this folder (`-holdout4-v1` is the
v1 comparison).

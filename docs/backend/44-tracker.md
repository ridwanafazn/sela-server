# Habit tracker (addiction tracker)

Date: 2026-12-09
Status: phases 1 (data, API, export) and 3 (AI permission, prompt context,
prompt rules) implemented on branch `feat/tracker`. Not deployed. Mobile decision:
`sela-mobile/docs/adr/0004-pelacak-tenang.md`.

## Product rules

- Calm. No badges, ranks, scores, or shame wording. The server returns facts
  (days, counts); the app chooses the words.
- A slip is an event, never a reset of history.
- The AI reads trackers only after the user turns on a new permission, off by
  default. The data is sensitive.

## Data model (migration 27)

`trackers`

| Column | Type | Notes |
|---|---|---|
| `id` | uuid PK | Client-generated allowed, for offline create |
| `user_id` | uuid | FK `users`, `ON DELETE CASCADE` |
| `kind` | varchar(20) | `smoking`, `vaping`, `alcohol`, `gambling`, `adult_content`, `gaming`, `social_media`, `substances`, `shopping`, `food`, `other` |
| `name` | varchar(40) | Label; required for `other`, optional otherwise |
| `goal` | varchar(10) | `quit` or `reduce` |
| `show_days` | boolean | Default true |
| `started_at` | timestamptz | When the first run began; may be in the past |
| `archived_at` | timestamptz | Null while active |
| `created_at`, `updated_at` | timestamptz | |

`tracker_events`

| Column | Type | Notes |
|---|---|---|
| `id` | uuid PK | Client-generated, makes offline retry idempotent |
| `tracker_id` | uuid | FK `trackers`, `ON DELETE CASCADE` |
| `user_id` | uuid | FK `users`, `ON DELETE CASCADE` |
| `kind` | varchar(10) | `start`, `urge`, `slip`, `note` |
| `occurred_at` | timestamptz | When it happened, not when it synced |
| `note` | varchar(500) | Optional. Never embedded, never sent to AI in v1 |
| `created_at` | timestamptz | |

Deleting is real: no soft-delete column, and events go with their tracker. The
AI permission is `privacy_preferences.tracker_context_enabled` (default false),
added in migration 28.

Derived, not stored: current run (from the latest `start` or `slip`), longest
run (the current one counts), `total_days` (whole days since `started_at`, slips
included), slip count, slips in 60 days, urges in 30 days, last slip. For
`reduce` goals the run figures are null and the counts stay. Hour-of-day of
urges is left for phase 3, where the user's timezone is at hand.

## API (OpenAPI bump)

| Method | Path | Purpose |
|---|---|---|
| GET | `/trackers` | List active trackers with summary |
| POST | `/trackers` | Create; optional client `id` makes a retry return the same tracker (200) |
| GET | `/trackers/{id}` | One tracker with summary |
| PATCH | `/trackers/{id}` | Rename, change goal, `show_days`, `started_at`, archive |
| DELETE | `/trackers/{id}` | Hard delete, with its events |
| GET | `/trackers/{id}/events` | Cursor-paginated, newest first |
| POST | `/trackers/{id}/events` | Add an event; optional client `id` is idempotent (200 on retry) |
| DELETE | `/trackers/{id}/events/{eventId}` | Remove a mistaken event |

Follow the `theme` module layout: `model.go`, `repository.go`, `service.go`,
`handler.go`, and a wiring block in `internal/app/app.go`.

## AI (phase 3)

- Source of truth is SQL. Trackers are structured data, so no embeddings (see
  `21-rag-architecture-and-assessment.md`).
- Allowed only when `tracker_context_enabled` is true and `ai_context_mode` is
  not `none`. A failed lookup also means no. `tracker.ContextBlock` renders
  kind, goal, days tracked, current and longest run, last slip date, slips
  (total and 60 days) and urges (30 days), for active trackers. No notes. A
  tracker with `show_days` false gets no day figure and no date, only event
  counts, and a line telling the model not to state days. Names are escaped.
  Usual hours are not sent: they are not stored.
- The block uses plain words, not stored codes ("social media", "wants to cut
  down", "times restarted"), because on the A35 the model repeated
  `social_media`, `reduce` and "slip" back to the user. The prompt also tells it
  to answer in the response language, never to say "slip" or "relapse", and not
  to list every figure.
- The block reaches the Companion, through `BuildSystemPromptWithTrackers`, and
  insight generation, through `tracker.Service.AIContext` (the same gate and
  the same block). Memory extraction and embeddings do not read trackers.
- Insights (`insight/v4`, 2026-12-09) read trackers on request and on schedule,
  because both run through `GenerationService.Process`. A tracker is background,
  not a source: it has no id, it does not count toward the evidence threshold
  (at least two distinct eligible sources, confidence 0.40), and the prompt
  tells the model never to cite it, never to put it in `observation` or
  `summary`, and to treat its figures as of today, not the period. An evidence
  id that is not a real source rejects the whole output, which is why the rule
  is in the prompt and was checked live. A failed lookup is logged and the
  insight is written without trackers.
- Prompt `companion/v4` (section "Habits and dependence"): a slip is not a
  failure, no praise or ranking of streaks, no pushing; no tapering, detox,
  dose or medication advice, because stopping alcohol or some drugs suddenly can
  be dangerous, so refer to a doctor or treatment service. The rule is always on,
  not only when a tracker is shared.
- Tests: prompt-injection cases for a tracker name in `internal/evaluation`,
  block and prompt unit tests, and integration tests for the default, the
  round trip, and mode `none` overriding the switch.
- Insight tests: prompt unit tests for the tracker section, integration tests
  `TestInsightReadsTrackersOnlyWhenAllowed` (off, on, failed lookup, no reader,
  off again) and `TestInsightTrackersDoNotCountAsEvidence`, and a live check
  (`internal/modules/insight/live_trackers_test.go`, build tag `liveeval`).
  Run on 2026-12-09: 18 answers (6 scenarios, 3 runs), none rejected by the
  output checks, none breaking a pattern rule. In 4 of the 15 answers with a
  shared tracker the model mentioned it once in `interpretation`, in plain
  words, without a figure, praise or ranking.

## Privacy

- Data export and account deletion must include both tables.
- Turning the permission off removes trackers from AI context at once.
- Log no tracker names, kinds, or notes.

## Crisis resources

Verified 2026-12-09: Healing119, 119 ext 8 (Ministry of Health), already in
`internal/platform/safety/resources.json`. BNN call center 184 was checked on
bnn.go.id on 2026-12-09 (home page footer and /kontak: "Call Center: 184"). It
is the agency's general call center, for information and reports, not a
counseling line, and the site shows no WhatsApp number. It is not in
`resources.json`, because that list appears in suicide-crisis messages. The app
shows it only in the care note of the `substances` tracker. `reviewed` stays
false for every locale. No new number goes in before a human checks it.

## Rules the code enforces

- Kinds and goals are fixed lists. Kind `other` needs a name (40 characters).
- Times may be in the past (at most 50 years) and at most 5 minutes ahead.
  An event cannot be earlier than `started_at`, and `started_at` cannot move
  past a logged event.
- `*_days` figures are whole 24-hour periods counted in UTC, not calendar days
  in the user's timezone. A client that counts offline must use the same rule,
  or show `current_run_started_at` instead, or the app and the AI will differ by
  a day.
- A note is at most 500 characters; control characters are rejected.
- At most 20 trackers per user, archived ones included.
- Another user's tracker or event answers 404. A client id that belongs to
  another user answers 409.

## Phase 1 status

| Task | State |
|---|---|
| 1.1 migration 27 | done |
| 1.2 `tracker` module | done |
| 1.3 handler and routes | done |
| 1.4 OpenAPI 1.11.0, mobile doc sync | done |
| 1.5 export and account deletion | done, tested |
| 1.6 unit and integration tests | done; full integration suite passes |

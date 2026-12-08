# Habit tracker (addiction tracker)

Date: 2026-12-09
Status: phase 1 (data, API, export) implemented on branch `feat/tracker`; AI
context and the permission toggle are phase 3. Not deployed. Mobile decision:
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
AI permission (`privacy_preferences.tracker_ai_enabled`, default false) comes
with phase 3 in its own migration, because nothing reads it before then.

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
- When `tracker_ai_enabled` is true, `BuildSystemPrompt` in the conversation
  module gets a compact block: kind, goal, current run, longest run, slips in
  60 days, urges in 30 days, usual hours. No notes.
- Insights may later take trackers as a source type, with the existing
  evidence threshold (at least two distinct eligible sources, confidence 0.40).
- Prompt rule: no medical detox advice. Stopping alcohol or substances
  abruptly can be dangerous, so refer to a professional.
- Add cases next to the prompt-injection and safety tests.

## Privacy

- Data export and account deletion must include both tables.
- Turning the permission off removes trackers from AI context at once.
- Log no tracker names, kinds, or notes.

## Crisis resources

Verified 2026-12-09: Healing119, 119 ext 8 (Ministry of Health), already in
`internal/platform/safety/resources.json`. BNN call center 184 was seen in one
news item only, for information and reports, not counseling; do not add it
until checked on bnn.go.id. No new number goes in before a human checks it.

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

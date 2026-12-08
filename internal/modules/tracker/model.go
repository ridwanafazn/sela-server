// Package tracker stores habits a user wants to stop or reduce, and the events
// they log along the way. A slip is an event, never a reset of history, and the
// server returns facts (days, counts); the app chooses the words.
package tracker

import (
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Goals.
const (
	GoalQuit   = "quit"
	GoalReduce = "reduce"
)

// Event kinds. A slip or a start begins a new run.
const (
	EventStart = "start"
	EventUrge  = "urge"
	EventSlip  = "slip"
	EventNote  = "note"
)

// KindOther is the tracker kind whose name is required.
const KindOther = "other"

const (
	maxNameRunes    = 40
	maxNoteRunes    = 500
	maxTrackers     = 20
	defaultPageSize = 50
	maxPageSize     = 100
	futureSkew      = 5 * time.Minute
	maxAge          = 50 * 365 * 24 * time.Hour
	day             = 24 * time.Hour
)

var trackerKinds = map[string]bool{
	"smoking": true, "vaping": true, "alcohol": true, "gambling": true,
	"adult_content": true, "gaming": true, "social_media": true,
	"substances": true, "shopping": true, "food": true, KindOther: true,
}

var eventKinds = map[string]bool{
	EventStart: true, EventUrge: true, EventSlip: true, EventNote: true,
}

// Tracker is one stored tracker.
type Tracker struct {
	ID         string
	UserID     string
	Kind       string
	Name       *string
	Goal       string
	ShowDays   bool
	StartedAt  time.Time
	ArchivedAt *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Event is one logged event.
type Event struct {
	ID         string    `json:"id"`
	TrackerID  string    `json:"tracker_id"`
	Kind       string    `json:"kind"`
	OccurredAt time.Time `json:"occurred_at"`
	Note       *string   `json:"note"`
	CreatedAt  time.Time `json:"created_at"`
}

// Summary is what the events add up to. Run figures are null for a tracker
// whose goal is to reduce, because a run has no meaning there.
type Summary struct {
	CurrentRunStartedAt *time.Time `json:"current_run_started_at"`
	CurrentRunDays      *int       `json:"current_run_days"`
	LongestRunDays      *int       `json:"longest_run_days"`
	// TotalDays is whole days since the tracker began, slips included.
	TotalDays  int        `json:"total_days"`
	SlipCount  int        `json:"slip_count"`
	Slips60d   int        `json:"slips_60d"`
	Urges30d   int        `json:"urges_30d"`
	LastSlipAt *time.Time `json:"last_slip_at"`
}

// View is the API representation of a tracker.
type View struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	Name       *string    `json:"name"`
	Goal       string     `json:"goal"`
	ShowDays   bool       `json:"show_days"`
	StartedAt  time.Time  `json:"started_at"`
	ArchivedAt *time.Time `json:"archived_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	Summary    Summary    `json:"summary"`
}

// EventPage is one page of events, newest first.
type EventPage struct {
	Items      []Event
	NextCursor *string
	HasMore    bool
}

// counts are the per-tracker totals the repository returns.
type counts struct {
	TrackerID string
	SlipCount int
	Slips60d  int
	Urges30d  int
	LastSlip  *time.Time
}

func newView(t Tracker, boundaries []time.Time, c counts, now time.Time) View {
	return View{
		ID: t.ID, Kind: t.Kind, Name: t.Name, Goal: t.Goal, ShowDays: t.ShowDays,
		StartedAt: t.StartedAt, ArchivedAt: t.ArchivedAt,
		CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
		Summary: summarize(t, boundaries, c, now),
	}
}

// summarize derives the figures from the run boundaries (the times of every
// slip and start) and the event counts.
func summarize(t Tracker, boundaries []time.Time, c counts, now time.Time) Summary {
	summary := Summary{
		TotalDays:  wholeDays(t.StartedAt, now),
		SlipCount:  c.SlipCount,
		Slips60d:   c.Slips60d,
		Urges30d:   c.Urges30d,
		LastSlipAt: c.LastSlip,
	}
	if t.Goal != GoalQuit {
		return summary
	}

	starts := []time.Time{t.StartedAt}
	for _, at := range boundaries {
		if at.After(t.StartedAt) {
			starts = append(starts, at)
		}
	}
	sort.Slice(starts, func(a, b int) bool { return starts[a].Before(starts[b]) })

	longest := 0
	for i, from := range starts {
		to := now
		if i+1 < len(starts) {
			to = starts[i+1]
		}
		if days := wholeDays(from, to); days > longest {
			longest = days
		}
	}
	current := starts[len(starts)-1]
	currentDays := wholeDays(current, now)
	summary.CurrentRunStartedAt = &current
	summary.CurrentRunDays = &currentDays
	summary.LongestRunDays = &longest
	return summary
}

func wholeDays(from, to time.Time) int {
	if !to.After(from) {
		return 0
	}
	return int(to.Sub(from) / day)
}

// cleanName trims and collapses whitespace. It reports false for a name with a
// control character or more than 40 characters. An empty name is valid and
// returns nil.
func cleanName(raw string) (*string, bool) {
	if strings.ContainsFunc(raw, unicode.IsControl) {
		return nil, false
	}
	name := strings.Join(strings.Fields(raw), " ")
	if name == "" {
		return nil, true
	}
	if utf8.RuneCountInString(name) > maxNameRunes {
		return nil, false
	}
	return &name, true
}

// cleanNote trims a note. Line breaks and tabs stay; other control characters
// are rejected. An empty note is valid and returns nil.
func cleanNote(raw string) (*string, bool) {
	for _, r := range raw {
		if unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r' {
			return nil, false
		}
	}
	note := strings.TrimSpace(raw)
	if note == "" {
		return nil, true
	}
	if utf8.RuneCountInString(note) > maxNoteRunes {
		return nil, false
	}
	return &note, true
}

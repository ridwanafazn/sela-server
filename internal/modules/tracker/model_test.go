package tracker

import (
	"strings"
	"testing"
	"time"
)

var base = time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

func at(days float64) time.Time {
	return base.Add(time.Duration(days * float64(day)))
}

func intIs(t *testing.T, name string, got *int, want int) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s is nil, want %d", name, want)
	}
	if *got != want {
		t.Fatalf("%s = %d, want %d", name, *got, want)
	}
}

func TestSummarizeFirstRun(t *testing.T) {
	tracker := Tracker{Goal: GoalQuit, StartedAt: base}
	got := summarize(tracker, nil, counts{}, at(12.5))

	intIs(t, "current", got.CurrentRunDays, 12)
	intIs(t, "longest", got.LongestRunDays, 12)
	if got.TotalDays != 12 {
		t.Fatalf("total = %d, want 12", got.TotalDays)
	}
	if !got.CurrentRunStartedAt.Equal(base) {
		t.Fatalf("run started at %v, want %v", got.CurrentRunStartedAt, base)
	}
}

func TestSummarizeSlipStartsAnotherRunAndKeepsTheLongest(t *testing.T) {
	tracker := Tracker{Goal: GoalQuit, StartedAt: base}
	// 30 days, a slip, then 4 days.
	got := summarize(tracker, []time.Time{at(30)}, counts{SlipCount: 1}, at(34.2))

	intIs(t, "current", got.CurrentRunDays, 4)
	intIs(t, "longest", got.LongestRunDays, 30)
	if got.TotalDays != 34 {
		t.Fatalf("total = %d, want 34", got.TotalDays)
	}
	if got.SlipCount != 1 {
		t.Fatalf("slip count = %d, want 1", got.SlipCount)
	}
}

func TestSummarizeCurrentRunCanBeTheLongest(t *testing.T) {
	tracker := Tracker{Goal: GoalQuit, StartedAt: base}
	got := summarize(tracker, []time.Time{at(2), at(3)}, counts{}, at(20))

	intIs(t, "current", got.CurrentRunDays, 17)
	intIs(t, "longest", got.LongestRunDays, 17)
}

func TestSummarizeIgnoresBoundariesBeforeStartAndSortsThem(t *testing.T) {
	tracker := Tracker{Goal: GoalQuit, StartedAt: base}
	got := summarize(tracker, []time.Time{at(10), at(-5), at(4)}, counts{}, at(12))

	intIs(t, "current", got.CurrentRunDays, 2)
	intIs(t, "longest", got.LongestRunDays, 6)
}

func TestSummarizeReduceHasNoRunFigures(t *testing.T) {
	tracker := Tracker{Goal: GoalReduce, StartedAt: base}
	got := summarize(tracker, []time.Time{at(3)}, counts{Urges30d: 9}, at(10))

	if got.CurrentRunDays != nil || got.LongestRunDays != nil || got.CurrentRunStartedAt != nil {
		t.Fatalf("reduce tracker has run figures: %+v", got)
	}
	if got.TotalDays != 10 || got.Urges30d != 9 {
		t.Fatalf("total = %d, urges = %d", got.TotalDays, got.Urges30d)
	}
}

func TestSummarizeStartInTheFutureCountsZeroDays(t *testing.T) {
	tracker := Tracker{Goal: GoalQuit, StartedAt: at(1)}
	got := summarize(tracker, nil, counts{}, base)

	intIs(t, "current", got.CurrentRunDays, 0)
	if got.TotalDays != 0 {
		t.Fatalf("total = %d, want 0", got.TotalDays)
	}
}

func TestCleanName(t *testing.T) {
	cases := []struct {
		raw  string
		want string
		nilV bool
		ok   bool
	}{
		{"  Rokok   kretek ", "Rokok kretek", false, true},
		{"", "", true, true},
		{"   ", "", true, true},
		{strings.Repeat("a", 40), strings.Repeat("a", 40), false, true},
		{strings.Repeat("a", 41), "", true, false},
		{"bad\x00name", "", true, false},
		{"two\nlines", "", true, false},
	}
	for _, c := range cases {
		got, ok := cleanName(c.raw)
		if ok != c.ok {
			t.Fatalf("cleanName(%q) ok = %v, want %v", c.raw, ok, c.ok)
		}
		if c.nilV != (got == nil) {
			t.Fatalf("cleanName(%q) = %v, nil want %v", c.raw, got, c.nilV)
		}
		if got != nil && *got != c.want {
			t.Fatalf("cleanName(%q) = %q, want %q", c.raw, *got, c.want)
		}
	}
}

func TestCleanNote(t *testing.T) {
	if got, ok := cleanNote("  capek,\nmalam ini  "); !ok || got == nil || *got != "capek,\nmalam ini" {
		t.Fatalf("keeps line breaks: %v %v", got, ok)
	}
	if got, ok := cleanNote("  "); !ok || got != nil {
		t.Fatalf("blank note should be nil: %v %v", got, ok)
	}
	if _, ok := cleanNote(strings.Repeat("a", 501)); ok {
		t.Fatal("501 characters accepted")
	}
	if _, ok := cleanNote(strings.Repeat("é", 500)); !ok {
		t.Fatal("500 multi-byte characters rejected")
	}
	if _, ok := cleanNote("bell\a"); ok {
		t.Fatal("control character accepted")
	}
}

func TestCursorRoundTrip(t *testing.T) {
	when := time.Date(2026, 12, 9, 10, 11, 12, 123456000, time.UTC)
	id := "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b"

	gotAt, gotID, err := decodeCursor(encodeCursor(when, id))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !gotAt.Equal(when) || gotID != id {
		t.Fatalf("round trip = %v %s", gotAt, gotID)
	}
	for _, bad := range []string{"", "###", "e30", encodeCursor(when, "not-a-uuid")} {
		if _, _, err := decodeCursor(bad); err == nil {
			t.Fatalf("decodeCursor(%q) accepted", bad)
		}
	}
}

func TestCheckTime(t *testing.T) {
	now := base
	if checkTime("t", now.Add(time.Minute), now) != nil {
		t.Fatal("a minute of clock skew rejected")
	}
	if checkTime("t", now.Add(time.Hour), now) == nil {
		t.Fatal("future accepted")
	}
	if checkTime("t", now.Add(-60*365*day), now) == nil {
		t.Fatal("60 years ago accepted")
	}
}

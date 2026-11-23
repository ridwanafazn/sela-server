package timequery

import (
	"testing"
	"time"
)

func TestParseDatasetTemporalQueries(t *testing.T) {
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		query string
		start string
		end   string
	}{
		{"Apa yang saya tulis bulan September 2026?", "2026-09-01", "2026-10-01"},
		{"What did I write in September 2026?", "2026-09-01", "2026-10-01"},
		{"jurnal bulan Agustus 2026", "2026-08-01", "2026-09-01"},
		{"August 2026 entries", "2026-08-01", "2026-09-01"},
		{"awal November 2026", "2026-11-01", "2026-11-11"},
		{"October 2026", "2026-10-01", "2026-11-01"},
		{"tahun lalu", "2025-01-01", "2026-01-01"},
		{"early 2026", "2026-01-01", "2026-05-01"},
		{"minggu pertama Juli 2026", "2026-07-01", "2026-07-08"},
		{"July 2026", "2026-07-01", "2026-08-01"},
		{"bulan Mei 2026", "2026-05-01", "2026-06-01"},
		{"May 2026", "2026-05-01", "2026-06-01"},
	}
	for _, test := range tests {
		t.Run(test.query, func(t *testing.T) {
			got := Parse(test.query, now, time.UTC)
			if !got.Matched {
				t.Fatalf("expected a match, got %+v", got)
			}
			if start := got.Start.Format("2006-01-02"); start != test.start {
				t.Errorf("start = %s, want %s", start, test.start)
			}
			if end := got.End.Format("2006-01-02"); end != test.end {
				t.Errorf("end = %s, want %s", end, test.end)
			}
		})
	}
}

func TestParseRelativeRanges(t *testing.T) {
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC) // Monday.
	tests := []struct {
		query string
		start string
		end   string
	}{
		{"today", "2026-11-23", "2026-11-24"},
		{"kemarin", "2026-11-22", "2026-11-23"},
		{"minggu ini", "2026-11-23", "2026-11-30"},
		{"minggu lalu", "2026-11-16", "2026-11-23"},
		{"bulan ini", "2026-11-01", "2026-12-01"},
		{"bulan lalu", "2026-10-01", "2026-11-01"},
		{"tahun ini", "2026-01-01", "2027-01-01"},
	}
	for _, test := range tests {
		t.Run(test.query, func(t *testing.T) {
			got := Parse(test.query, now, time.UTC)
			if !got.Matched {
				t.Fatalf("expected a match, got %+v", got)
			}
			if start := got.Start.Format("2006-01-02"); start != test.start {
				t.Errorf("start = %s, want %s", start, test.start)
			}
			if end := got.End.Format("2006-01-02"); end != test.end {
				t.Errorf("end = %s, want %s", end, test.end)
			}
		})
	}
}

func TestParseNonTemporalQuery(t *testing.T) {
	if got := Parse("Bagaimana saya biasanya merespons stres kerja?", time.Now(), time.UTC); got.Matched {
		t.Fatalf("unexpected match: %+v", got)
	}
	if got := Parse("May I ask what I wrote about sleep?", time.Now(), time.UTC); got.Matched {
		t.Fatalf("modal may was treated as a month: %+v", got)
	}
}

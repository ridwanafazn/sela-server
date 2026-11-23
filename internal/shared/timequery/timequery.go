// Package timequery parses conservative Indonesian and English date phrases
// into half-open ranges. It is used to filter journal retrieval by entry date.
package timequery

import (
	"strconv"
	"strings"
	"time"
)

// Range is a half-open date range: Start <= date < End.
type Range struct {
	Start   time.Time
	End     time.Time
	Label   string
	Matched bool
}

var monthNames = map[string]time.Month{
	"januari": time.January, "january": time.January, "jan": time.January,
	"februari": time.February, "february": time.February, "feb": time.February,
	"maret": time.March, "march": time.March, "mar": time.March,
	"april": time.April, "apr": time.April,
	"mei": time.May, "may": time.May,
	"juni": time.June, "june": time.June, "jun": time.June,
	"juli": time.July, "july": time.July, "jul": time.July,
	"agustus": time.August, "august": time.August, "agu": time.August, "aug": time.August,
	"september": time.September, "sept": time.September, "sep": time.September,
	"oktober": time.October, "october": time.October, "okt": time.October, "oct": time.October,
	"november": time.November, "nov": time.November,
	"desember": time.December, "december": time.December, "des": time.December, "dec": time.December,
}

// Parse returns a date range when the query contains a recognized temporal
// phrase. It returns Matched=false for non-temporal queries.
func Parse(query string, now time.Time, location *time.Location) Range {
	if location == nil {
		location = time.UTC
	}
	local := now.In(location)
	text := strings.ToLower(strings.TrimSpace(query))
	if text == "" {
		return Range{}
	}
	firstDay := time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, location)

	switch {
	case containsAny(text, "hari ini", "today"):
		start := startOfDay(local)
		return Range{Start: start, End: start.AddDate(0, 0, 1), Label: "today", Matched: true}
	case containsAny(text, "kemarin", "yesterday"):
		start := startOfDay(local).AddDate(0, 0, -1)
		return Range{Start: start, End: start.AddDate(0, 0, 1), Label: "yesterday", Matched: true}
	case containsAny(text, "minggu ini", "this week"):
		start := startOfWeek(local)
		return Range{Start: start, End: start.AddDate(0, 0, 7), Label: "this week", Matched: true}
	case containsAny(text, "minggu lalu", "last week"):
		start := startOfWeek(local).AddDate(0, 0, -7)
		return Range{Start: start, End: start.AddDate(0, 0, 7), Label: "last week", Matched: true}
	case containsAny(text, "bulan ini", "this month"):
		return Range{Start: firstDay, End: firstDay.AddDate(0, 1, 0), Label: "this month", Matched: true}
	case containsAny(text, "bulan lalu", "last month"):
		start := firstDay.AddDate(0, -1, 0)
		return Range{Start: start, End: firstDay, Label: "last month", Matched: true}
	case containsAny(text, "tahun ini", "this year"):
		start := time.Date(local.Year(), 1, 1, 0, 0, 0, 0, location)
		return Range{Start: start, End: start.AddDate(1, 0, 0), Label: "this year", Matched: true}
	case containsAny(text, "tahun lalu", "last year"):
		start := time.Date(local.Year()-1, 1, 1, 0, 0, 0, 0, location)
		return Range{Start: start, End: start.AddDate(1, 0, 0), Label: "last year", Matched: true}
	}

	words := strings.FieldsFunc(text, func(value rune) bool {
		return !isLetterOrDigit(value)
	})
	year := 0
	monthIndex := -1
	month := time.Month(0)
	for index, word := range words {
		if parsed, err := strconv.Atoi(word); err == nil {
			if parsed >= 1900 && parsed <= 2200 {
				year = parsed
			}
			continue
		}
		if candidate, ok := monthNames[word]; ok {
			month = candidate
			monthIndex = index
		}
	}

	if monthIndex >= 0 {
		if year == 0 && words[monthIndex] == "may" {
			return Range{}
		}
		if year == 0 {
			year = local.Year()
		}
		start := time.Date(year, month, 1, 0, 0, 0, 0, location)
		end := start.AddDate(0, 1, 0)
		label := month.String() + " " + strconv.Itoa(year)
		if containsAny(text, "awal", "early") {
			end = start.AddDate(0, 0, 10)
			label = "early " + label
		}
		if containsAny(text, "minggu pertama", "first week") {
			end = start.AddDate(0, 0, 7)
			label = "first week of " + label
		}
		return Range{Start: start, End: end, Label: label, Matched: true}
	}

	if year != 0 {
		if containsAny(text, "early", "awal") {
			start := time.Date(year, time.January, 1, 0, 0, 0, 0, location)
			return Range{Start: start, End: start.AddDate(0, 4, 0), Label: "early " + strconv.Itoa(year), Matched: true}
		}
		start := time.Date(year, time.January, 1, 0, 0, 0, 0, location)
		return Range{Start: start, End: start.AddDate(1, 0, 0), Label: strconv.Itoa(year), Matched: true}
	}

	return Range{}
}

func startOfDay(value time.Time) time.Time {
	return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, value.Location())
}

func startOfWeek(value time.Time) time.Time {
	day := startOfDay(value)
	offset := (int(day.Weekday()) + 6) % 7 // Monday = 0.
	return day.AddDate(0, 0, -offset)
}

func containsAny(text string, values ...string) bool {
	for _, value := range values {
		if strings.Contains(text, value) {
			return true
		}
	}
	return false
}

func isLetterOrDigit(value rune) bool {
	return (value >= 'a' && value <= 'z') || (value >= '0' && value <= '9') ||
		(value >= 'A' && value <= 'Z')
}

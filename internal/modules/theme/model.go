// Package theme stores the subjects a user keeps writing about. A model may
// suggest them when the user has allowed it; the user can always add, remove,
// rename, merge, and delete them.
package theme

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Link sources.
const (
	SourceAI   = "ai"
	SourceUser = "user"
)

const (
	maxNameRunes       = 40
	maxThemesPerEntry  = 10
	maxEntriesPerTheme = 100
	excerptRunes       = 200
)

// Ref identifies a theme.
type Ref struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// JournalTheme is a theme attached to one journal.
type JournalTheme struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Source string `json:"source"`
}

// Mark is one journal that carries a theme.
type Mark struct {
	JournalID string `json:"journal_id"`
	EntryDate string `json:"entry_date"`
}

// Summary is a theme with the dates it was written about.
type Summary struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	EntryCount int    `json:"entry_count"`
	LastDate   string `json:"last_date"`
	Entries    []Mark `json:"entries"`
}

// Overview is the theme list for a date range.
type Overview struct {
	JournalCount int       `json:"journal_count"`
	Themes       []Summary `json:"themes"`
}

// Entry is one journal shown on a theme's page.
type Entry struct {
	JournalID string  `json:"journal_id"`
	EntryDate string  `json:"entry_date"`
	Title     *string `json:"title"`
	Excerpt   string  `json:"excerpt"`
	Themes    []Ref   `json:"themes"`
}

// Detail is a theme with its journals.
type Detail struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Entries []Entry `json:"entries"`
}

// CleanName trims and collapses whitespace. It reports false when the result is
// not a usable theme name.
func CleanName(raw string) (string, bool) {
	if strings.ContainsFunc(raw, unicode.IsControl) {
		return "", false
	}
	name := strings.Join(strings.Fields(raw), " ")
	length := utf8.RuneCountInString(name)
	if length == 0 || length > maxNameRunes {
		return "", false
	}
	return name, true
}

// NormalizeName is the key two names share when they mean the same theme.
func NormalizeName(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

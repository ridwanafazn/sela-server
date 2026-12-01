package conversation

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/ridwanafazn/sela-server/internal/modules/journal"
)

func TestCompanionSourcesAreBoundedAndDeduplicated(t *testing.T) {
	title := "Jalan pagi"
	journals := []journal.RetrievedJournal{
		{
			JournalID: "j1",
			Title:     &title,
			Excerpt:   "Aku berjalan pagi.   Pikiran terasa lebih tenang.",
			Content:   "full content",
			EntryDate: time.Date(2026, 1, 19, 0, 0, 0, 0, time.UTC),
		},
		{
			JournalID: "j1",
			Title:     &title,
			Excerpt:   "duplicate chunk from the same journal",
			EntryDate: time.Date(2026, 1, 19, 0, 0, 0, 0, time.UTC),
		},
		{
			JournalID: "j2",
			Excerpt:   strings.Repeat("panjang ", 100),
			EntryDate: time.Date(2026, 2, 2, 0, 0, 0, 0, time.UTC),
		},
		{JournalID: "j3", EntryDate: time.Date(2026, 3, 3, 0, 0, 0, 0, time.UTC)},
		{JournalID: "j4", EntryDate: time.Date(2026, 4, 4, 0, 0, 0, 0, time.UTC)},
		{JournalID: "j5", EntryDate: time.Date(2026, 5, 5, 0, 0, 0, 0, time.UTC)},
		{JournalID: "j6", EntryDate: time.Date(2026, 6, 6, 0, 0, 0, 0, time.UTC)},
	}

	sources := companionSources(journals)
	if len(sources) != maxCompanionSources {
		t.Fatalf("sources = %d, want %d", len(sources), maxCompanionSources)
	}
	if sources[0].JournalID != "j1" || sources[0].Date != "2026-01-19" {
		t.Errorf("first source = %+v", sources[0])
	}
	if sources[0].Snippet != "Aku berjalan pagi. Pikiran terasa lebih tenang." {
		t.Errorf("snippet = %q", sources[0].Snippet)
	}
	if got := len([]rune(sources[1].Snippet)); got > maxCompanionSnippetRunes {
		t.Errorf("snippet runes = %d, want <= %d", got, maxCompanionSnippetRunes)
	}
	if sources[1].Title != nil {
		t.Errorf("missing title should stay nil, got %v", sources[1].Title)
	}
}

func TestMessageViewIncludesStoredSources(t *testing.T) {
	metadata, err := json.Marshal(map[string]any{
		"sources": []SourceView{{
			JournalID: "journal-1",
			Date:      "2026-01-19",
			Title:     ptrString("Jalan pagi"),
			Snippet:   "Pikiran terasa lebih tenang.",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	view := newMessageView(&Message{
		ID:        "message-1",
		Role:      RoleAssistant,
		Content:   "Aku menemukan catatan itu.",
		Metadata:  metadata,
		CreatedAt: time.Now(),
	})
	if len(view.Sources) != 1 || view.Sources[0].JournalID != "journal-1" {
		t.Fatalf("sources = %+v", view.Sources)
	}
}

func TestMessageViewWithoutSourcesOmitsThem(t *testing.T) {
	view := newMessageView(&Message{ID: "message-1", Role: RoleAssistant})
	if len(view.Sources) != 0 {
		t.Fatalf("sources = %+v, want none", view.Sources)
	}
}

func ptrString(value string) *string { return &value }

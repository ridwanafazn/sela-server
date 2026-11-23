//go:build integration

package integration_test

import (
	"context"
	"testing"

	"github.com/ridwanafazn/sela-server/internal/modules/journal"
)

func TestTemporalRetrievalUsesEntryDate(t *testing.T) {
	router, db := newAPI(t, testConfig())
	ctx := context.Background()
	user := newTestUser(t, router)

	september := mustCreateJournal(t, router, user.AccessToken, map[string]any{
		"content":    "September reflection about a calm month.",
		"entry_date": "2026-09-12",
	})
	october := mustCreateJournal(t, router, user.AccessToken, map[string]any{
		"content":    "October reflection about a busy month.",
		"entry_date": "2026-10-12",
	})

	service := journal.NewRetrievalService(
		journal.NewRepository(db.Gorm),
		nil,
		"fake-embedding-768",
		768,
		journal.DefaultChunkOptions().Version(),
		testLogger(),
	)
	results, err := service.Retrieve(ctx, user.User.ID, "September 2026", 8)
	if err != nil {
		t.Fatalf("retrieve: %v", err)
	}
	if len(results) != 1 || results[0].JournalID != september.ID {
		t.Fatalf("results = %+v, want only September journal %s", results, september.ID)
	}
	for _, result := range results {
		if result.JournalID == october.ID {
			t.Fatal("October journal was returned for a September query")
		}
	}
}

//go:build integration

package integration_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/conversation"
	"github.com/ridwanafazn/sela-server/internal/modules/insight"
	"github.com/ridwanafazn/sela-server/internal/modules/journal"
	"github.com/ridwanafazn/sela-server/internal/modules/memory"
	"github.com/ridwanafazn/sela-server/internal/modules/privacy"
)

type failingContextPrivacy struct{}

func (failingContextPrivacy) AIContextMode(context.Context, string) (string, error) {
	return privacy.ContextNone, errors.New("privacy preference store unavailable")
}

type failingExtractionPrivacy struct{}

func (failingExtractionPrivacy) MemoryExtractionEnabled(context.Context, string) (bool, error) {
	return false, errors.New("privacy preference store unavailable")
}

type captureLLM struct {
	calls  int
	system string
}

func (c *captureLLM) Generate(_ context.Context, request ai.GenerateRequest) (*ai.GenerateResponse, error) {
	c.calls++
	c.system = request.System
	return &ai.GenerateResponse{
		Content:      "privacy-safe response",
		Model:        "fake-chat",
		FinishReason: "stop",
		Usage:        ai.Usage{InputTokens: 1, OutputTokens: 1},
	}, nil
}

func TestCompanionPrivacyLookupFailureFailsClosed(t *testing.T) {
	router, db := newAPI(t, testConfig())
	ctx := context.Background()
	user := newTestUser(t, router)

	const (
		journalMarker = "COMPANION_PRIVACY_JOURNAL_MARKER work stress"
		memoryMarker  = "COMPANION_PRIVACY_MEMORY_MARKER work stress"
	)

	entry := mustCreateJournal(t, router, user.AccessToken, map[string]any{
		"content":    journalMarker,
		"entry_date": "2026-11-20",
	})

	memoryRepo := memory.NewRepository(db.Gorm)
	category := "work"
	confidence := 0.9
	now := time.Now().UTC()
	seed := memory.Memory{
		ID:          uuid.NewString(),
		UserID:      user.User.ID,
		Content:     memoryMarker,
		Category:    &category,
		Status:      memory.StatusActive,
		Confidence:  &confidence,
		SourceCount: 1,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := memoryRepo.Create(ctx, &seed, journalSourceRef(entry.ID), nil); err != nil {
		t.Fatalf("seed memory: %v", err)
	}

	journalRepo := journal.NewRepository(db.Gorm)
	retrieval := journal.NewRetrievalService(
		journalRepo,
		ai.NewFakeEmbedding(768),
		"fake-embedding-768",
		768,
		journal.DefaultChunkOptions().Version(),
		testLogger(),
	)
	memoryService := memory.NewService(memoryRepo, testLogger())
	llm := &captureLLM{}

	service := conversation.NewService(
		conversation.NewRepository(db.Gorm),
		retrieval,
		memoryService,
		nil,
		nil,
		nil,
		"fake",
		llm,
		nil,
		conversation.Limits{},
		"fake-chat",
		testLogger(),
	).WithPrivacy(failingContextPrivacy{})

	conv, err := service.CreateConversation(ctx, user.User.ID, nil)
	if err != nil {
		t.Fatalf("create conversation: %v", err)
	}

	payload, err := service.SendMessage(
		ctx,
		user.User.ID,
		conv.ID,
		uuid.NewString(),
		"I feel stressed about work.",
	)
	if err != nil {
		t.Fatalf("send message: %v", err)
	}
	if payload.AssistantMessage.Content == "" {
		t.Fatal("assistant response is empty")
	}
	if llm.calls != 1 {
		t.Fatalf("llm calls = %d, want 1", llm.calls)
	}

	for _, marker := range []string{journalMarker, memoryMarker} {
		if strings.Contains(llm.system, marker) {
			t.Errorf("fail-open: prompt contains %q", marker)
		}
	}
	if !strings.Contains(llm.system, "No relevant journal entries were found.") {
		t.Error("prompt does not show that journal retrieval was skipped")
	}
	if !strings.Contains(llm.system, "No personal memories were retrieved.") {
		t.Error("prompt does not show that memory retrieval was skipped")
	}
}

func TestInsightPrivacyLookupFailureRetries(t *testing.T) {
	router, db := newAPI(t, testConfig())
	ctx := context.Background()
	user := newTestUser(t, router)

	mustCreateJournal(t, router, user.AccessToken, map[string]any{
		"content":    "An eligible journal for the insight period.",
		"entry_date": "2026-11-20",
	})

	llm := &captureLLM{}
	generation := insight.NewGenerationService(
		insight.NewRepository(db.Gorm),
		llm,
		"fake-chat",
		"fake",
		nil,
		testLogger(),
	).WithPrivacy(failingContextPrivacy{})

	result, err := generation.Process(ctx, uuid.NewString(), user.User.ID, insight.JobPayload{
		Period:         "custom",
		StartDate:      "2026-11-01",
		EndDate:        "2026-11-30",
		GenerationType: "custom",
	})
	if err == nil {
		t.Fatalf("expected a retryable privacy error, got result %+v", result)
	}
	if !strings.Contains(err.Error(), "privacy") {
		t.Errorf("error = %q, want a privacy preference error", err)
	}
	if llm.calls != 0 {
		t.Errorf("llm calls = %d, want 0", llm.calls)
	}

	var count int
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT count(*) FROM insights WHERE user_id = $1`, user.User.ID,
	).Scan(&count); err != nil {
		t.Fatalf("count insights: %v", err)
	}
	if count != 0 {
		t.Errorf("insights = %d, want 0", count)
	}
}

func TestMemoryExtractionPrivacyLookupFailureRetries(t *testing.T) {
	router, db := newAPI(t, testConfig())
	ctx := context.Background()
	user := newTestUser(t, router)

	entry := mustCreateJournal(t, router, user.AccessToken, map[string]any{
		"content":    "A journal entry that must not be extracted without a privacy decision.",
		"entry_date": "2026-11-20",
	})

	llm := &captureLLM{}
	extraction := memory.NewExtractionService(
		memory.NewRepository(db.Gorm),
		llm,
		"fake-chat",
		"fake",
		nil,
		testLogger(),
	).WithPrivacy(failingExtractionPrivacy{})

	if err := extraction.ProcessJournal(ctx, entry.ID); err == nil {
		t.Fatal("expected a retryable privacy error")
	} else if !strings.Contains(err.Error(), "privacy") {
		t.Errorf("error = %q, want a privacy preference error", err)
	}

	if llm.calls != 0 {
		t.Errorf("llm calls = %d, want 0", llm.calls)
	}

	var count int
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT count(*) FROM personal_memories WHERE user_id = $1`, user.User.ID,
	).Scan(&count); err != nil {
		t.Fatalf("count memories: %v", err)
	}
	if count != 0 {
		t.Errorf("memories = %d, want 0", count)
	}
}

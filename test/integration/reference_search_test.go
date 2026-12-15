//go:build integration

package integration_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/conversation"
	"github.com/ridwanafazn/sela-server/internal/modules/journal"
	"github.com/ridwanafazn/sela-server/internal/modules/memory"
	"github.com/ridwanafazn/sela-server/internal/platform/reference"
	"github.com/ridwanafazn/sela-server/internal/platform/safety"
)

// termLLM names a concept when asked for a search term and records the system
// prompt of each reply.
type termLLM struct {
	mu     sync.Mutex
	system string
	terms  int
}

func (l *termLLM) Generate(_ context.Context, request ai.GenerateRequest) (*ai.GenerateResponse, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if strings.Contains(request.System, "literature search term") {
		l.terms++
		return &ai.GenerateResponse{Content: "sunk cost fallacy", Model: "fake-chat"}, nil
	}
	l.system = request.System
	return &ai.GenerateResponse{Content: "Jawaban.", Model: "fake-chat"}, nil
}

type fakeFinder struct{ terms []string }

func (f *fakeFinder) Find(_ context.Context, term string) []reference.Reference {
	f.terms = append(f.terms, term)
	return []reference.Reference{{Title: "The sunk cost effect", Authors: "A One", Year: 1985, URL: "https://openalex.org/W1", Summary: "Summary Marker"}}
}

func TestCompanionLooksUpOnlyWhenAskedWhy(t *testing.T) {
	router, db := newAPI(t, testConfig())
	ctx := context.Background()
	user := newTestUser(t, router)

	llm, finder := &termLLM{}, &fakeFinder{}
	safetyService, err := safety.NewService("")
	if err != nil {
		t.Fatalf("safety: %v", err)
	}
	service := conversation.NewService(
		conversation.NewRepository(db.Gorm),
		journal.NewRetrievalService(
			journal.NewRepository(db.Gorm), ai.NewFakeEmbedding(768), "fake-embedding-768", 768,
			journal.DefaultChunkOptions().Version(), testLogger(),
		),
		memory.NewService(memory.NewRepository(db.Gorm), testLogger()),
		nil, safetyService, nil, "fake", llm, nil, conversation.Limits{}, "fake-chat", testLogger(),
	).WithReferences(finder)
	conv, err := service.CreateConversation(ctx, user.User.ID, nil)
	if err != nil {
		t.Fatalf("create conversation: %v", err)
	}
	send := func(content string) conversation.MessageView {
		t.Helper()
		payload, err := service.SendMessage(ctx, user.User.ID, conv.ID, uuid.NewString(), content)
		if err != nil {
			t.Fatalf("send message: %v", err)
		}
		return payload.AssistantMessage
	}

	if got := send("Aku cuma mau cerita soal hari ini."); len(got.References) != 0 || llm.terms != 0 {
		t.Fatalf("a story was looked up: %+v, terms %d", got.References, llm.terms)
	}

	reply := send("Kenapa aku susah pergi?")
	if len(reply.References) != 1 || reply.References[0].URL != "https://openalex.org/W1" {
		t.Fatalf("references = %+v", reply.References)
	}
	if !strings.Contains(llm.system, "Summary Marker") {
		t.Error("the model did not get the summary")
	}
	if len(finder.terms) != 1 || finder.terms[0] != "sunk cost fallacy" {
		t.Errorf("sent to the search: %q, want only the concept", finder.terms)
	}

	page, err := service.ListMessages(ctx, user.User.ID, conv.ID, "", 0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if got := page.Items[len(page.Items)-1].References; len(got) != 1 {
		t.Errorf("stored references = %+v", got)
	}

	// Risk: no search, whatever is asked.
	llm.terms = 0
	if got := send("Kenapa aku pengen mati aja?"); len(got.References) != 0 || llm.terms != 0 {
		t.Errorf("a message at risk was looked up: %+v", got.References)
	}
}

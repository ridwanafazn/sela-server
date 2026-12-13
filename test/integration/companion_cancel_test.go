//go:build integration

package integration_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/conversation"
)

// gatedLLM answers only after the first call, which it holds until the caller
// gives up, or fails while broken is set.
type gatedLLM struct {
	entered chan struct{}
	calls   int
	broken  bool
}

func (g *gatedLLM) Generate(ctx context.Context, _ ai.GenerateRequest) (*ai.GenerateResponse, error) {
	g.calls++
	if g.broken {
		return nil, ai.ErrUnavailable
	}
	if g.calls == 1 {
		close(g.entered)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return &ai.GenerateResponse{Content: "Aku di sini.", Model: "fake-chat", FinishReason: "stop"}, nil
}

func TestCompanionSendThatGetsNoReplyLeavesNothing(t *testing.T) {
	router, db := newAPI(t, testConfig())
	ctx := context.Background()
	user := newTestUser(t, router)
	llm := &gatedLLM{entered: make(chan struct{})}

	service := conversation.NewService(
		conversation.NewRepository(db.Gorm),
		nil, nil, nil, nil, nil,
		"fake", llm, nil, conversation.Limits{}, "fake-chat",
		testLogger(),
	).WithPrivacy(failingContextPrivacy{})

	conv, err := service.CreateConversation(ctx, user.User.ID, nil)
	if err != nil {
		t.Fatalf("create conversation: %v", err)
	}
	stored := func() int {
		t.Helper()
		var count int
		if err := db.Gorm.Raw(`SELECT count(*) FROM messages WHERE conversation_id = ?`, conv.ID).Scan(&count).Error; err != nil {
			t.Fatalf("count messages: %v", err)
		}
		return count
	}
	key := uuid.NewString()
	const text = "Hari ini terasa berat."

	// Stopped by the client while the model was answering.
	stopping, stop := context.WithCancel(ctx)
	go func() {
		<-llm.entered
		stop()
	}()
	if _, err := service.SendMessage(stopping, user.User.ID, conv.ID, key, text); err == nil {
		t.Fatal("a stopped send returned a reply")
	}
	if got := stored(); got != 0 {
		t.Fatalf("messages after a stop = %d, want 0", got)
	}

	// Failed by the provider.
	llm.broken = true
	if _, err := service.SendMessage(ctx, user.User.ID, conv.ID, key, text); err == nil {
		t.Fatal("a failed send returned a reply")
	}
	if got := stored(); got != 0 {
		t.Fatalf("messages after a failure = %d, want 0", got)
	}

	// The same key works at once: nothing is left as "still being processed".
	llm.broken = false
	if _, err := service.SendMessage(ctx, user.User.ID, conv.ID, key, text); err != nil {
		t.Fatalf("send after a stop: %v", err)
	}
	if got := stored(); got != 2 {
		t.Fatalf("messages after a reply = %d, want 2", got)
	}

	// A replay of an answered send keeps both messages.
	if _, err := service.SendMessage(ctx, user.User.ID, conv.ID, key, text); err != nil {
		t.Fatalf("replay: %v", err)
	}
	if got := stored(); got != 2 {
		t.Fatalf("messages after a replay = %d, want 2", got)
	}
}

//go:build integration

package integration_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/conversation"
	"github.com/ridwanafazn/sela-server/internal/shared/pgvector"
)

func TestConversationSummaryAndMessageEmbeddings(t *testing.T) {
	router, db := newAPI(t, testConfig())
	user := newTestUser(t, router)
	conversationRecord := mustCreateConversation(t, router, user.AccessToken, "Long conversation")

	ctx := t.Context()
	now := time.Now().UTC()
	messageIDs := make([]string, 0, 30)
	createdAt := make([]time.Time, 0, 30)
	for index := 0; index < 30; index++ {
		id := uuid.NewString()
		role := "user"
		if index%2 == 1 {
			role = "assistant"
		}
		content := fmt.Sprintf("Message %d about work, sleep, and the future.", index)
		created := now.Add(time.Duration(index) * time.Minute)
		if _, err := db.SQL.ExecContext(ctx,
			`INSERT INTO messages (id, conversation_id, user_id, role, content, created_at)
			 VALUES ($1, $2, $3, $4, $5, $6)`,
			id, conversationRecord.ID, user.User.ID, role, content, created,
		); err != nil {
			t.Fatalf("insert message %d: %v", index, err)
		}
		messageIDs = append(messageIDs, id)
		createdAt = append(createdAt, created)
	}

	repo := conversation.NewRepository(db.Gorm)
	summaryService := conversation.NewSummaryService(
		repo,
		&ai.FakeLLM{Reply: "The user has been discussing work stress, sleep, and future plans."},
		"fake-chat", "fake", nil, testLogger(),
	)
	if err := summaryService.Process(ctx, user.User.ID, conversationRecord.ID); err != nil {
		t.Fatalf("process summary: %v", err)
	}

	var summary string
	var messageCount int
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT summary, message_count FROM conversation_summaries
		 WHERE conversation_id = $1 ORDER BY created_at DESC, id DESC LIMIT 1`,
		conversationRecord.ID,
	).Scan(&summary, &messageCount); err != nil {
		t.Fatalf("load summary: %v", err)
	}
	if summary == "" || messageCount != 10 {
		t.Errorf("summary = %q, messages = %d; want non-empty summary covering 10 messages", summary, messageCount)
	}

	embeddingProvider := ai.NewFakeEmbedding(768)
	embeddingService := conversation.NewMessageEmbeddingService(
		repo, embeddingProvider, "fake-embedding-768", 768, testLogger(),
	)
	for _, messageID := range messageIDs {
		if err := embeddingService.ProcessMessage(ctx, messageID); err != nil {
			t.Fatalf("embed message %s: %v", messageID, err)
		}
	}

	var embeddingCount int
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT count(*) FROM message_embeddings WHERE conversation_id = $1`,
		conversationRecord.ID,
	).Scan(&embeddingCount); err != nil {
		t.Fatalf("count message embeddings: %v", err)
	}
	if embeddingCount != 30 {
		t.Errorf("message embeddings = %d, want 30", embeddingCount)
	}

	response, err := embeddingProvider.Embed(ctx, ai.EmbeddingRequest{
		Model: "fake-embedding-768",
		Texts: []string{"Message 0 about work, sleep, and the future."},
	})
	if err != nil {
		t.Fatalf("embed recall query: %v", err)
	}
	recalled, err := repo.RecallMessages(
		ctx,
		user.User.ID,
		conversationRecord.ID,
		pgvector.Format(response.Embeddings[0]),
		"fake-embedding-768",
		createdAt[10],
		messageIDs[10],
		4,
	)
	if err != nil {
		t.Fatalf("recall messages: %v", err)
	}
	found := false
	for _, message := range recalled {
		if message.ID == messageIDs[0] {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("recalled messages do not include the exact-match old message: %+v", recalled)
	}
}

package conversation

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"

	"gorm.io/gorm"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/shared/pgvector"
)

// MessageEmbeddingService computes and stores conversation-message vectors.
type MessageEmbeddingService struct {
	repo       *Repository
	embeddings ai.EmbeddingProvider
	model      string
	dimension  int
	log        *slog.Logger
}

// NewMessageEmbeddingService creates the message embedding pipeline.
func NewMessageEmbeddingService(
	repo *Repository,
	embeddings ai.EmbeddingProvider,
	model string,
	dimension int,
	log *slog.Logger,
) *MessageEmbeddingService {
	if dimension <= 0 {
		dimension = 768
	}
	if log == nil {
		log = slog.Default()
	}
	return &MessageEmbeddingService{
		repo:       repo,
		embeddings: embeddings,
		model:      model,
		dimension:  dimension,
		log:        log,
	}
}

// ProcessMessage embeds one message in a non-deleted conversation.
func (s *MessageEmbeddingService) ProcessMessage(ctx context.Context, messageID string) error {
	if s.embeddings == nil {
		return fmt.Errorf("%w: embedding provider is not configured", ai.ErrInvalidRequest)
	}
	message, err := s.repo.MessageForEmbedding(ctx, messageID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if message.Content == "" {
		return nil
	}

	response, err := s.embeddings.Embed(ctx, ai.EmbeddingRequest{
		Model: s.model,
		Texts: []string{message.Content},
	})
	if err != nil {
		return fmt.Errorf("embed message: %w", err)
	}
	if len(response.Embeddings) != 1 {
		return fmt.Errorf("%w: expected one message embedding, got %d", ai.ErrInvalidResponse, len(response.Embeddings))
	}
	if len(response.Embeddings[0]) != s.dimension {
		return fmt.Errorf("%w: expected %d dimensions, got %d", ai.ErrDimensionMismatch, s.dimension, len(response.Embeddings[0]))
	}

	if err := s.repo.UpsertMessageEmbedding(
		ctx,
		message,
		s.model,
		messageContentHash(message.Content),
		pgvector.Format(response.Embeddings[0]),
	); err != nil {
		return err
	}

	s.log.InfoContext(ctx, "message embedding stored",
		slog.String("message_id", message.ID),
		slog.String("conversation_id", message.ConversationID),
		slog.String("model", s.model),
	)
	return nil
}

// MessageContentHash returns the MD5 hash used to pair message content with
// its vector. It matches PostgreSQL's md5(text).
func MessageContentHash(content string) string {
	return messageContentHash(content)
}

func messageContentHash(content string) string {
	sum := md5.Sum([]byte(content))
	return hex.EncodeToString(sum[:])
}

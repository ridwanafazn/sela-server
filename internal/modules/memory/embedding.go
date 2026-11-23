package memory

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"log/slog"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/shared/pgvector"
)

// ContentHash returns the MD5 hex digest used to pair memory content with its
// vector. It matches PostgreSQL's md5(text).
func ContentHash(content string) string {
	sum := md5.Sum([]byte(content))
	return hex.EncodeToString(sum[:])
}

// EmbeddingService computes and stores personal-memory vectors.
type EmbeddingService struct {
	repo       *Repository
	embeddings ai.EmbeddingProvider
	model      string
	dimension  int
	log        *slog.Logger
}

// NewEmbeddingService creates the memory embedding pipeline.
func NewEmbeddingService(
	repo *Repository,
	embeddings ai.EmbeddingProvider,
	model string,
	dimension int,
	log *slog.Logger,
) *EmbeddingService {
	if dimension <= 0 {
		dimension = 768
	}
	if log == nil {
		log = slog.Default()
	}
	return &EmbeddingService{
		repo:       repo,
		embeddings: embeddings,
		model:      model,
		dimension:  dimension,
		log:        log,
	}
}

// ProcessMemory embeds one active or candidate memory. Rejected, superseded,
// and deleted memories are skipped.
func (s *EmbeddingService) ProcessMemory(ctx context.Context, memoryID string) error {
	if s.embeddings == nil {
		return fmt.Errorf("%w: embedding provider is not configured", ai.ErrInvalidRequest)
	}

	memory, err := s.repo.MemoryForEmbedding(ctx, memoryID)
	if err != nil {
		return err
	}
	if memory.Status != StatusActive && memory.Status != StatusCandidate {
		s.log.DebugContext(ctx, "skipped embedding for inactive memory",
			slog.String("memory_id", memoryID),
			slog.String("status", memory.Status),
		)
		return nil
	}

	response, err := s.embeddings.Embed(ctx, ai.EmbeddingRequest{
		Model: s.model,
		Texts: []string{memory.Content},
	})
	if err != nil {
		return fmt.Errorf("embed memory: %w", err)
	}
	if len(response.Embeddings) != 1 {
		return fmt.Errorf("%w: expected one memory embedding, got %d", ai.ErrInvalidResponse, len(response.Embeddings))
	}
	if len(response.Embeddings[0]) != s.dimension {
		return fmt.Errorf("%w: expected %d dimensions, got %d", ai.ErrDimensionMismatch, s.dimension, len(response.Embeddings[0]))
	}

	if err := s.repo.UpsertMemoryEmbedding(
		ctx,
		memory.ID,
		memory.UserID,
		s.model,
		memory.Content,
		pgvector.Format(response.Embeddings[0]),
	); err != nil {
		return err
	}

	s.log.InfoContext(ctx, "memory embedding stored",
		slog.String("memory_id", memory.ID),
		slog.String("model", s.model),
	)
	return nil
}

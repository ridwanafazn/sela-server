//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/job"
	"github.com/ridwanafazn/sela-server/internal/modules/memory"
	"github.com/ridwanafazn/sela-server/internal/shared/pgvector"
)

type unitEmbedding struct{}

func (unitEmbedding) Embed(_ context.Context, request ai.EmbeddingRequest) (*ai.EmbeddingResponse, error) {
	vectors := make([][]float32, 0, len(request.Texts))
	for range request.Texts {
		vector := make([]float32, 768)
		vector[0] = 1
		vectors = append(vectors, vector)
	}
	return &ai.EmbeddingResponse{Model: request.Model, Embeddings: vectors}, nil
}

func unitVector() string {
	vector := make([]float32, 768)
	vector[0] = 1
	return pgvector.Format(vector)
}

func TestMemoryHybridCandidatesUseEmbeddingAndRejectStaleContent(t *testing.T) {
	router, db := newAPI(t, testConfig())
	ctx := context.Background()
	user := newTestUser(t, router)
	now := time.Now().UTC()
	memoryID := uuid.NewString()

	if err := db.Gorm.Exec(
		`INSERT INTO personal_memories
		 (id, user_id, content, category, sensitivity, status, confidence,
		  source_count, supersedes_memory_id, last_confirmed_at, created_at, updated_at)
		 VALUES (?, ?, ?, 'goal', 'normal', 'active', 0.9, 0, NULL, ?, ?, ?)`,
		memoryID, user.User.ID, "The user wants to complete a marathon.", now, now, now,
	).Error; err != nil {
		t.Fatalf("insert memory: %v", err)
	}
	if err := db.Gorm.Exec(
		`INSERT INTO memory_embeddings
		 (id, user_id, memory_id, embedding_model, content_hash, embedding, created_at)
		 VALUES (?, ?, ?, 'test-embedding', md5(?), ?::vector, now())`,
		uuid.NewString(), user.User.ID, memoryID, "The user wants to complete a marathon.", unitVector(),
	).Error; err != nil {
		t.Fatalf("insert memory embedding: %v", err)
	}

	repo := memory.NewRepository(db.Gorm)
	results, err := repo.HybridRetrievalCandidates(ctx, user.User.ID, "zzz", unitVector(), "test-embedding", 5)
	if err != nil {
		t.Fatalf("hybrid candidates: %v", err)
	}
	if len(results) != 1 || results[0].ID != memoryID {
		t.Fatalf("results = %+v, want memory %s", results, memoryID)
	}
	if results[0].VectorScore < 0.99 {
		t.Errorf("vector score = %f, want near 1", results[0].VectorScore)
	}

	if err := db.Gorm.Exec(
		`UPDATE personal_memories SET content = ?, updated_at = ? WHERE id = ?`,
		"Changed content that no longer matches the stored vector.", now.Add(time.Minute), memoryID,
	).Error; err != nil {
		t.Fatalf("update memory: %v", err)
	}
	results, err = repo.HybridRetrievalCandidates(ctx, user.User.ID, "zzz", unitVector(), "test-embedding", 5)
	if err != nil {
		t.Fatalf("hybrid candidates after update: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("stale embedding was used: %+v", results)
	}
}

func TestMemoryContentUpdateEnqueuesEmbedding(t *testing.T) {
	router, db := newAPI(t, testConfig())
	ctx := context.Background()
	user := newTestUser(t, router)
	now := time.Now().UTC()
	memoryID := uuid.NewString()

	if err := db.Gorm.Exec(
		`INSERT INTO personal_memories
		 (id, user_id, content, category, sensitivity, status, confidence,
		  source_count, supersedes_memory_id, last_confirmed_at, created_at, updated_at)
		 VALUES (?, ?, ?, 'goal', 'normal', 'candidate', 0.9, 0, NULL, ?, ?, ?)`,
		memoryID, user.User.ID, "The user wants to complete a marathon.", now, now, now,
	).Error; err != nil {
		t.Fatalf("insert memory: %v", err)
	}

	service := memory.NewService(memory.NewRepository(db.Gorm), testLogger()).
		WithQueue(job.NewQueue(db.Gorm)).
		WithEmbeddings(unitEmbedding{}, "test-embedding", 768)
	content := "The user now wants to run a half marathon."
	if _, err := service.Update(ctx, user.User.ID, memoryID, memory.UpdateInput{Content: &content}); err != nil {
		t.Fatalf("update memory: %v", err)
	}
	next := "The user now wants to run a full marathon."
	if _, err := service.Update(ctx, user.User.ID, memoryID, memory.UpdateInput{Content: &next}); err != nil {
		t.Fatalf("second update memory: %v", err)
	}

	var count int
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT count(*) FROM scheduled_jobs
		 WHERE user_id = $1 AND job_type = 'memory.embedding' AND status = 'pending'`,
		user.User.ID,
	).Scan(&count); err != nil {
		t.Fatalf("count memory embedding jobs: %v", err)
	}
	if count != 2 {
		t.Fatalf("memory embedding jobs = %d, want 2 content-versioned jobs", count)
	}
}

func TestMemoryEmbeddingServiceStoresAndUpdatesVector(t *testing.T) {
	router, db := newAPI(t, testConfig())
	ctx := context.Background()
	user := newTestUser(t, router)
	now := time.Now().UTC()
	memoryID := uuid.NewString()

	if err := db.Gorm.Exec(
		`INSERT INTO personal_memories
		 (id, user_id, content, category, sensitivity, status, confidence,
		  source_count, supersedes_memory_id, last_confirmed_at, created_at, updated_at)
		 VALUES (?, ?, ?, 'goal', 'normal', 'active', 0.9, 0, NULL, ?, ?, ?)`,
		memoryID, user.User.ID, "The user wants to complete a marathon.", now, now, now,
	).Error; err != nil {
		t.Fatalf("insert memory: %v", err)
	}

	service := memory.NewEmbeddingService(
		memory.NewRepository(db.Gorm),
		unitEmbedding{},
		"test-embedding",
		768,
		testLogger(),
	)
	if err := service.ProcessMemory(ctx, memoryID); err != nil {
		t.Fatalf("process memory: %v", err)
	}

	var storedHash string
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT content_hash FROM memory_embeddings WHERE memory_id = $1 AND embedding_model = 'test-embedding'`,
		memoryID,
	).Scan(&storedHash); err != nil {
		t.Fatalf("load embedding: %v", err)
	}
	var currentHash string
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT md5(content) FROM personal_memories WHERE id = $1`,
		memoryID,
	).Scan(&currentHash); err != nil {
		t.Fatalf("load memory hash: %v", err)
	}
	if storedHash != currentHash {
		t.Fatalf("stored hash = %s, current = %s", storedHash, currentHash)
	}

	if err := db.Gorm.Exec(
		`UPDATE personal_memories SET content = ?, updated_at = ? WHERE id = ?`,
		"The user now wants to run a half marathon.", now.Add(time.Minute), memoryID,
	).Error; err != nil {
		t.Fatalf("update memory: %v", err)
	}
	if err := service.ProcessMemory(ctx, memoryID); err != nil {
		t.Fatalf("reprocess memory: %v", err)
	}
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT content_hash FROM memory_embeddings WHERE memory_id = $1 AND embedding_model = 'test-embedding'`,
		memoryID,
	).Scan(&storedHash); err != nil {
		t.Fatalf("reload embedding: %v", err)
	}
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT md5(content) FROM personal_memories WHERE id = $1`,
		memoryID,
	).Scan(&currentHash); err != nil {
		t.Fatalf("reload memory hash: %v", err)
	}
	if storedHash != currentHash {
		t.Fatalf("embedding was not refreshed: stored = %s, current = %s", storedHash, currentHash)
	}
}

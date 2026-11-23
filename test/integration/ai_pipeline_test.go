//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/job"
	"github.com/ridwanafazn/sela-server/internal/modules/journal"
	"github.com/ridwanafazn/sela-server/internal/shared/tokenbudget"
)

func processAllJobs(t *testing.T, worker *job.Worker) {
	t.Helper()

	for {
		processed, err := worker.ProcessOnce(context.Background())
		if err != nil {
			t.Fatalf("process job: %v", err)
		}
		if !processed {
			return
		}
	}
}

func TestEmbeddingPipelineAndHybridRetrieval(t *testing.T) {
	router, db := newAPI(t, testConfig())
	ctx := context.Background()
	user := newTestUser(t, router)

	sleepJournal := mustCreateJournal(t, router, user.AccessToken, map[string]any{
		"title":      "Late night",
		"content":    "I could not sleep well and kept thinking about work.",
		"entry_date": "2026-11-10",
	})
	walkJournal := mustCreateJournal(t, router, user.AccessToken, map[string]any{
		"title":      "A walk",
		"content":    "A calm walk by the river helped me reset.",
		"entry_date": "2026-11-09",
	})
	draft := mustCreateDraft(t, router, user.AccessToken, "sleep draft that must stay out of retrieval")

	var pending int
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT count(*) FROM scheduled_jobs WHERE user_id = $1 AND job_type = $2 AND status = 'pending'`,
		user.User.ID, job.TypeJournalEmbedding,
	).Scan(&pending); err != nil {
		t.Fatalf("count embedding jobs: %v", err)
	}
	if pending != 2 {
		t.Fatalf("pending embedding jobs = %d, want 2 (active journals only)", pending)
	}
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT count(*) FROM scheduled_jobs WHERE user_id = $1 AND job_type = $2 AND status = 'pending'`,
		user.User.ID, job.TypeJournalMemoryExtraction,
	).Scan(&pending); err != nil {
		t.Fatalf("count extraction jobs: %v", err)
	}
	if pending != 2 {
		t.Fatalf("pending memory extraction jobs = %d, want 2 (active journals only)", pending)
	}

	repo := journal.NewRepository(db.Gorm)
	embeddings := ai.NewFakeEmbedding(768)
	embeddingService := journal.NewEmbeddingService(repo, embeddings, "fake-embedding-768", "fake", 768, nil, testLogger())

	queue := job.NewQueue(db.Gorm)
	worker := job.NewWorker(queue, map[string]job.Handler{
		job.TypeJournalEmbedding: job.HandlerFunc(func(ctx context.Context, claimed *job.Job) error {
			var payload struct {
				JournalID string `json:"journal_id"`
			}
			if err := json.Unmarshal(claimed.Payload, &payload); err != nil {
				return err
			}
			return embeddingService.ProcessJournal(ctx, payload.JournalID)
		}),
		job.TypeJournalMemoryExtraction: job.HandlerFunc(func(context.Context, *job.Job) error {
			return nil
		}),
		"test.retry": job.HandlerFunc(func(context.Context, *job.Job) error {
			return ai.ErrRateLimited
		}),
		"test.fail": job.HandlerFunc(func(context.Context, *job.Job) error {
			return ai.ErrInvalidRequest
		}),
	}, "test-worker", time.Millisecond, testLogger())

	processAllJobs(t, worker)

	for _, journalID := range []string{sleepJournal.ID, walkJournal.ID} {
		var chunkCount, dimensions int
		if err := db.SQL.QueryRowContext(ctx,
			`SELECT count(*), min(vector_dims(embedding)) FROM journal_embeddings WHERE journal_id = $1`,
			journalID,
		).Scan(&chunkCount, &dimensions); err != nil {
			t.Fatalf("load embeddings: %v", err)
		}
		if chunkCount < 1 {
			t.Errorf("journal %s has no embeddings", journalID)
		}
		if dimensions != 768 {
			t.Errorf("journal %s dimensions = %d, want 768", journalID, dimensions)
		}
	}

	var draftEmbeddings int
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT count(*) FROM journal_embeddings WHERE journal_id = $1`, draft.ID,
	).Scan(&draftEmbeddings); err != nil {
		t.Fatalf("count draft embeddings: %v", err)
	}
	if draftEmbeddings != 0 {
		t.Errorf("draft has %d embeddings, want 0", draftEmbeddings)
	}

	retrieval := journal.NewRetrievalService(
		repo,
		embeddings,
		"fake-embedding-768",
		768,
		journal.DefaultChunkOptions().Version(),
		testLogger(),
	)

	// Exact content matches the vector and the full-text index.
	results, err := retrieval.Retrieve(ctx, user.User.ID, sleepJournal.Content, 8)
	if err != nil {
		t.Fatalf("retrieve: %v", err)
	}
	if len(results) == 0 || results[0].JournalID != sleepJournal.ID {
		t.Fatalf("top result = %+v, want journal %s", results, sleepJournal.ID)
	}
	if results[0].VectorScore <= 0 {
		t.Errorf("vector score = %f, want > 0", results[0].VectorScore)
	}
	for _, result := range results {
		if result.JournalID == draft.ID {
			t.Error("draft appeared in retrieval results")
		}
	}

	// Text-only query still finds the sleep journal and excludes the draft.
	textResults, err := retrieval.Retrieve(ctx, user.User.ID, "sleep", 8)
	if err != nil {
		t.Fatalf("text retrieve: %v", err)
	}
	foundSleep := false
	for _, result := range textResults {
		if result.JournalID == sleepJournal.ID {
			foundSleep = true
		}
		if result.JournalID == draft.ID {
			t.Error("draft appeared in text retrieval results")
		}
	}
	if !foundSleep {
		t.Error("sleep journal was not retrieved by full-text search")
	}

	naturalResults, err := retrieval.Retrieve(ctx, user.User.ID, "What have I written about sleep?", 8)
	if err != nil {
		t.Fatalf("natural language retrieve: %v", err)
	}
	foundNatural := false
	for _, result := range naturalResults {
		if result.JournalID == sleepJournal.ID {
			foundNatural = true
		}
	}
	if !foundNatural {
		t.Error("natural-language query did not retrieve the sleep journal")
	}

	// A different user must not see these journals.
	otherUser := newTestUser(t, router)
	otherResults, err := retrieval.Retrieve(ctx, otherUser.User.ID, sleepJournal.Content, 8)
	if err != nil {
		t.Fatalf("other user retrieve: %v", err)
	}
	if len(otherResults) != 0 {
		t.Errorf("other user retrieved %d journals, want 0", len(otherResults))
	}

	// Updating content enqueues a new embedding job and replaces vectors.
	var oldHash string
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT content_hash FROM journal_embeddings WHERE journal_id = $1 ORDER BY chunk_index LIMIT 1`,
		sleepJournal.ID,
	).Scan(&oldHash); err != nil {
		t.Fatalf("load old hash: %v", err)
	}

	updated := do(t, router, http.MethodPatch, journalAPIPath(sleepJournal.ID), requestOptions{
		token:   user.AccessToken,
		headers: map[string]string{"If-Match": "1"},
		body: map[string]any{
			"content": "Updated reflection about rest and recovery.",
		},
	})
	if updated.Status != http.StatusOK {
		t.Fatalf("update journal = %d: %s", updated.Status, updated.Body)
	}

	processAllJobs(t, worker)

	var newHash string
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT content_hash FROM journal_embeddings WHERE journal_id = $1 ORDER BY chunk_index LIMIT 1`,
		sleepJournal.ID,
	).Scan(&newHash); err != nil {
		t.Fatalf("load new hash: %v", err)
	}
	if newHash == oldHash {
		t.Error("content update did not replace the embedding hash")
	}

	// Deleting a journal removes its derived vectors.
	deleted := do(t, router, http.MethodDelete, journalAPIPath(sleepJournal.ID), requestOptions{
		token:   user.AccessToken,
		headers: map[string]string{"If-Match": "2"},
	})
	if deleted.Status != http.StatusNoContent {
		t.Fatalf("delete journal = %d: %s", deleted.Status, deleted.Body)
	}
	var afterDelete int
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT count(*) FROM journal_embeddings WHERE journal_id = $1`, sleepJournal.ID,
	).Scan(&afterDelete); err != nil {
		t.Fatalf("count deleted embeddings: %v", err)
	}
	if afterDelete != 0 {
		t.Errorf("embeddings after delete = %d, want 0", afterDelete)
	}
}

func TestVectorCandidatesFilterByEmbeddingModel(t *testing.T) {
	router, db := newAPI(t, testConfig())
	ctx := context.Background()
	user := newTestUser(t, router)

	entry := mustCreateJournal(t, router, user.AccessToken, map[string]any{
		"content":    "I could not sleep well because of work.",
		"entry_date": "2026-11-04",
	})

	repo := journal.NewRepository(db.Gorm)
	embeddingService := journal.NewEmbeddingService(repo, ai.NewFakeEmbedding(768), "fake-embedding-768", "fake", 768, nil, testLogger())
	if err := embeddingService.ProcessJournal(ctx, entry.ID); err != nil {
		t.Fatalf("process journal: %v", err)
	}

	var vector string
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT embedding::text FROM journal_embeddings WHERE journal_id = $1 LIMIT 1`, entry.ID,
	).Scan(&vector); err != nil {
		t.Fatalf("load vector: %v", err)
	}

	current, err := repo.VectorCandidates(
		ctx,
		user.User.ID,
		vector,
		"fake-embedding-768",
		journal.DefaultChunkOptions().Version(),
		10,
	)
	if err != nil {
		t.Fatalf("current model candidates: %v", err)
	}
	if len(current) != 1 || current[0].JournalID != entry.ID {
		t.Fatalf("current model candidates = %+v, want the journal", current)
	}

	if _, err := db.SQL.ExecContext(ctx,
		`UPDATE journal_embeddings SET embedding_model = 'old-model' WHERE journal_id = $1`, entry.ID,
	); err != nil {
		t.Fatalf("update embedding model: %v", err)
	}

	current, err = repo.VectorCandidates(
		ctx,
		user.User.ID,
		vector,
		"fake-embedding-768",
		journal.DefaultChunkOptions().Version(),
		10,
	)
	if err != nil {
		t.Fatalf("current model candidates after switch: %v", err)
	}
	if len(current) != 0 {
		t.Errorf("current model returned %d candidates from another model", len(current))
	}

	old, err := repo.VectorCandidates(
		ctx,
		user.User.ID,
		vector,
		"old-model",
		journal.DefaultChunkOptions().Version(),
		10,
	)
	if err != nil {
		t.Fatalf("old model candidates: %v", err)
	}
	if len(old) != 1 || old[0].JournalID != entry.ID {
		t.Errorf("old model candidates = %+v, want the journal", old)
	}
}

func TestVectorCandidatesAreScoreOrdered(t *testing.T) {
	router, db := newAPI(t, testConfig())
	ctx := context.Background()
	user := newTestUser(t, router)

	first := mustCreateJournal(t, router, user.AccessToken, map[string]any{
		"content":    "A calm walk by the river helped me reset.",
		"entry_date": "2026-11-08",
	})
	second := mustCreateJournal(t, router, user.AccessToken, map[string]any{
		"content":    "Work deadlines made me tense and sleepless.",
		"entry_date": "2026-11-09",
	})

	repo := journal.NewRepository(db.Gorm)
	embeddingService := journal.NewEmbeddingService(
		repo,
		ai.NewFakeEmbedding(768),
		"fake-embedding-768",
		"fake",
		768,
		nil,
		testLogger(),
	)
	for _, entry := range []journalPayload{first, second} {
		if err := embeddingService.ProcessJournal(ctx, entry.ID); err != nil {
			t.Fatalf("process embedding: %v", err)
		}
	}

	var vector string
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT embedding::text FROM journal_embeddings WHERE journal_id = $1 LIMIT 1`,
		first.ID,
	).Scan(&vector); err != nil {
		t.Fatalf("load vector: %v", err)
	}

	candidates, err := repo.VectorCandidates(
		ctx,
		user.User.ID,
		vector,
		"fake-embedding-768",
		journal.DefaultChunkOptions().Version(),
		10,
	)
	if err != nil {
		t.Fatalf("vector candidates: %v", err)
	}
	if len(candidates) < 2 {
		t.Fatalf("candidates = %d, want at least 2", len(candidates))
	}
	if candidates[0].JournalID != first.ID {
		t.Errorf("top candidate = %s, want %s", candidates[0].JournalID, first.ID)
	}
	for index := 1; index < len(candidates); index++ {
		if candidates[index].Score > candidates[index-1].Score {
			t.Fatalf("candidates are not score-ordered at index %d: %+v", index, candidates)
		}
	}
}

func TestVectorCandidatesDedupesBeforeLimit(t *testing.T) {
	router, db := newAPI(t, testConfig())
	ctx := context.Background()
	user := newTestUser(t, router)

	longEntry := mustCreateJournal(t, router, user.AccessToken, map[string]any{
		"content":    strings.Repeat("long reflection about work and rest ", 600),
		"entry_date": "2026-11-11",
	})
	shortEntry := mustCreateJournal(t, router, user.AccessToken, map[string]any{
		"content":    "A short entry about a calm walk.",
		"entry_date": "2026-11-12",
	})

	repo := journal.NewRepository(db.Gorm)
	embeddingService := journal.NewEmbeddingService(
		repo,
		ai.NewFakeEmbedding(768),
		"fake-embedding-768",
		"fake",
		768,
		nil,
		testLogger(),
	)
	for _, entry := range []journalPayload{longEntry, shortEntry} {
		if err := embeddingService.ProcessJournal(ctx, entry.ID); err != nil {
			t.Fatalf("process embedding: %v", err)
		}
	}

	var vector string
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT embedding::text FROM journal_embeddings WHERE journal_id = $1 ORDER BY chunk_index LIMIT 1`,
		longEntry.ID,
	).Scan(&vector); err != nil {
		t.Fatalf("load vector: %v", err)
	}

	candidates, err := repo.VectorCandidates(
		ctx,
		user.User.ID,
		vector,
		"fake-embedding-768",
		journal.DefaultChunkOptions().Version(),
		2,
	)
	if err != nil {
		t.Fatalf("vector candidates: %v", err)
	}
	if len(candidates) != 2 {
		t.Fatalf("candidates = %d, want 2 distinct journals", len(candidates))
	}
	seen := map[string]bool{}
	for _, candidate := range candidates {
		seen[candidate.JournalID] = true
	}
	if !seen[longEntry.ID] || !seen[shortEntry.ID] {
		t.Errorf("candidates = %+v, want both journals", candidates)
	}
}

func TestRetrievalUsesMatchedChunkExcerpt(t *testing.T) {
	router, db := newAPI(t, testConfig())
	ctx := context.Background()
	user := newTestUser(t, router)

	content := strings.Repeat("EARLY_ONLY reflection ", 500) +
		strings.Repeat("LATE_ONLY recovery ", 500) +
		"PASSAGE_MARKER jalan pagi membuat pikiran lebih tenang"
	chunks := journal.ChunkContent(content, journal.DefaultChunkOptions())
	if len(chunks) < 2 {
		t.Fatalf("chunks = %d, want at least 2", len(chunks))
	}
	query := chunks[len(chunks)-1].Text

	entry := mustCreateJournal(t, router, user.AccessToken, map[string]any{
		"content":    content,
		"entry_date": "2026-11-10",
	})

	repo := journal.NewRepository(db.Gorm)
	embeddingService := journal.NewEmbeddingService(
		repo,
		ai.NewFakeEmbedding(768),
		"fake-embedding-768",
		"fake",
		768,
		nil,
		testLogger(),
	)
	if err := embeddingService.ProcessJournal(ctx, entry.ID); err != nil {
		t.Fatalf("process embedding: %v", err)
	}

	retrieval := journal.NewRetrievalService(
		repo,
		ai.NewFakeEmbedding(768),
		"fake-embedding-768",
		768,
		journal.DefaultChunkOptions().Version(),
		testLogger(),
	)
	results, err := retrieval.Retrieve(ctx, user.User.ID, query, 8)
	if err != nil {
		t.Fatalf("retrieve: %v", err)
	}

	var found *journal.RetrievedJournal
	for index := range results {
		if results[index].JournalID == entry.ID {
			found = &results[index]
			break
		}
	}
	if found == nil {
		t.Fatal("journal was not retrieved")
	}
	if !strings.Contains(found.Excerpt, "LATE_ONLY") {
		t.Errorf("excerpt does not contain the matched late passage: %q", found.Excerpt)
	}
	if strings.Contains(found.Excerpt, "EARLY_ONLY") {
		t.Errorf("excerpt used the early passage instead of the matched chunk: %q", found.Excerpt)
	}
	if tokenbudget.Estimate(found.Excerpt) > journal.DefaultExcerptTokens {
		t.Errorf("excerpt tokens = %d, want <= %d", tokenbudget.Estimate(found.Excerpt), journal.DefaultExcerptTokens)
	}
	if found.Excerpt == content {
		t.Error("excerpt is the full content, want a bounded chunk excerpt")
	}

	wholeService := journal.NewRetrievalService(
		repo,
		ai.NewFakeEmbedding(768),
		"fake-embedding-768",
		768,
		journal.DefaultChunkOptions().Version(),
		testLogger(),
	).WithExcerpts(false)
	wholeResults, err := wholeService.Retrieve(ctx, user.User.ID, query, 8)
	if err != nil {
		t.Fatalf("retrieve without excerpts: %v", err)
	}
	for _, item := range wholeResults {
		if item.JournalID == entry.ID && item.Excerpt != "" {
			t.Errorf("excerpts disabled but excerpt is %q", item.Excerpt)
		}
	}
}

func TestEmbeddingVersionGuardPreventsStaleRetrieval(t *testing.T) {
	router, db := newAPI(t, testConfig())
	ctx := context.Background()
	user := newTestUser(t, router)

	entry := mustCreateJournal(t, router, user.AccessToken, map[string]any{
		"content":    "Original sleep reflection with work stress.",
		"entry_date": "2026-11-05",
	})

	repo := journal.NewRepository(db.Gorm)
	embeddingService := journal.NewEmbeddingService(
		repo,
		ai.NewFakeEmbedding(768),
		"fake-embedding-768",
		"fake",
		768,
		nil,
		testLogger(),
	)
	if err := embeddingService.ProcessJournal(ctx, entry.ID); err != nil {
		t.Fatalf("process original embedding: %v", err)
	}

	var oldVector string
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT embedding::text FROM journal_embeddings WHERE journal_id = $1 LIMIT 1`,
		entry.ID,
	).Scan(&oldVector); err != nil {
		t.Fatalf("load old vector: %v", err)
	}

	updated := do(t, router, http.MethodPatch, journalAPIPath(entry.ID), requestOptions{
		token:   user.AccessToken,
		headers: map[string]string{"If-Match": "1"},
		body:    map[string]any{"content": "Updated recovery reflection after rest."},
	})
	if updated.Status != http.StatusOK {
		t.Fatalf("update journal = %d: %s", updated.Status, updated.Body)
	}

	// The worker has not run yet. The old vector must not match the new
	// journal version.
	current, err := repo.VectorCandidates(
		ctx,
		user.User.ID,
		oldVector,
		"fake-embedding-768",
		journal.DefaultChunkOptions().Version(),
		10,
	)
	if err != nil {
		t.Fatalf("vector candidates before reprocessing: %v", err)
	}
	if len(current) != 0 {
		t.Fatalf("stale vector returned %d candidates, want 0", len(current))
	}

	if err := embeddingService.ProcessJournal(ctx, entry.ID); err != nil {
		t.Fatalf("process updated embedding: %v", err)
	}

	var newVector string
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT embedding::text FROM journal_embeddings WHERE journal_id = $1 LIMIT 1`,
		entry.ID,
	).Scan(&newVector); err != nil {
		t.Fatalf("load new vector: %v", err)
	}

	current, err = repo.VectorCandidates(
		ctx,
		user.User.ID,
		newVector,
		"fake-embedding-768",
		journal.DefaultChunkOptions().Version(),
		10,
	)
	if err != nil {
		t.Fatalf("vector candidates after reprocessing: %v", err)
	}
	if len(current) != 1 || current[0].JournalID != entry.ID {
		t.Errorf("current candidates = %+v, want the updated journal", current)
	}
}

func TestReplaceEmbeddingsRejectsStaleJournalVersion(t *testing.T) {
	router, db := newAPI(t, testConfig())
	ctx := context.Background()
	user := newTestUser(t, router)

	entry := mustCreateJournal(t, router, user.AccessToken, map[string]any{
		"content":    "A journal that must keep its current embedding.",
		"entry_date": "2026-11-07",
	})

	repo := journal.NewRepository(db.Gorm)
	embeddingService := journal.NewEmbeddingService(
		repo,
		ai.NewFakeEmbedding(768),
		"fake-embedding-768",
		"fake",
		768,
		nil,
		testLogger(),
	)
	if err := embeddingService.ProcessJournal(ctx, entry.ID); err != nil {
		t.Fatalf("process embedding: %v", err)
	}

	var before int
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT count(*) FROM journal_embeddings WHERE journal_id = $1`, entry.ID,
	).Scan(&before); err != nil {
		t.Fatalf("count embeddings before stale replace: %v", err)
	}

	chunks := journal.ChunkContent("replacement content", journal.DefaultChunkOptions())
	vectors := make([][]float32, len(chunks))
	for index := range vectors {
		vectors[index] = make([]float32, 768)
		vectors[index][0] = 0.5
	}

	err := repo.ReplaceEmbeddings(
		ctx,
		entry.ID,
		user.User.ID,
		entry.Version+10,
		journal.DefaultChunkOptions().Version(),
		chunks,
		vectors,
		"fake-embedding-768",
	)
	if !errors.Is(err, journal.ErrEmbeddingStale) {
		t.Fatalf("replace error = %v, want ErrEmbeddingStale", err)
	}

	var after int
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT count(*) FROM journal_embeddings WHERE journal_id = $1`, entry.ID,
	).Scan(&after); err != nil {
		t.Fatalf("count embeddings after stale replace: %v", err)
	}
	if after != before {
		t.Errorf("embeddings changed after stale replace: before=%d after=%d", before, after)
	}
}

func TestDraftTransitionRemovesEmbeddings(t *testing.T) {
	router, db := newAPI(t, testConfig())
	ctx := context.Background()
	user := newTestUser(t, router)

	entry := mustCreateJournal(t, router, user.AccessToken, map[string]any{
		"content":    "A draft transition should remove derived vectors.",
		"entry_date": "2026-11-06",
	})

	repo := journal.NewRepository(db.Gorm)
	embeddingService := journal.NewEmbeddingService(
		repo,
		ai.NewFakeEmbedding(768),
		"fake-embedding-768",
		"fake",
		768,
		nil,
		testLogger(),
	)
	if err := embeddingService.ProcessJournal(ctx, entry.ID); err != nil {
		t.Fatalf("process embedding: %v", err)
	}

	var count int
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT count(*) FROM journal_embeddings WHERE journal_id = $1`, entry.ID,
	).Scan(&count); err != nil {
		t.Fatalf("count embeddings: %v", err)
	}
	if count == 0 {
		t.Fatal("expected embeddings before the draft transition")
	}

	updated := do(t, router, http.MethodPatch, journalAPIPath(entry.ID), requestOptions{
		token:   user.AccessToken,
		headers: map[string]string{"If-Match": "1"},
		body:    map[string]any{"status": "draft"},
	})
	if updated.Status != http.StatusOK {
		t.Fatalf("draft transition = %d: %s", updated.Status, updated.Body)
	}

	if err := db.SQL.QueryRowContext(ctx,
		`SELECT count(*) FROM journal_embeddings WHERE journal_id = $1`, entry.ID,
	).Scan(&count); err != nil {
		t.Fatalf("count embeddings after draft transition: %v", err)
	}
	if count != 0 {
		t.Errorf("embeddings after draft transition = %d, want 0", count)
	}
}

func TestBackfillJobVariantsAreModelAndChunkingScoped(t *testing.T) {
	router, db := newAPI(t, testConfig())
	ctx := context.Background()
	user := newTestUser(t, router)

	entry := mustCreateJournal(t, router, user.AccessToken, map[string]any{
		"content":    "Backfill target content.",
		"entry_date": "2026-11-03",
	})
	if _, err := db.SQL.ExecContext(ctx,
		`DELETE FROM scheduled_jobs WHERE user_id = $1`, user.User.ID,
	); err != nil {
		t.Fatalf("clear jobs: %v", err)
	}

	queue := job.NewQueue(db.Gorm)
	hash := journal.ContentHash(entry.Content)
	now := time.Now().UTC()

	enqueue := func(model, chunkingVersion string) {
		t.Helper()
		if err := db.Gorm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			return queue.EnqueueJournalEmbeddingForModel(
				ctx, tx, user.User.ID, entry.ID, hash, model,
				chunkingVersion, now,
			)
		}); err != nil {
			t.Fatalf("enqueue model %s chunking %s: %v", model, chunkingVersion, err)
		}
	}

	chunkingV1 := journal.DefaultChunkOptions().Version()
	chunkingV2 := journal.ChunkOptions{
		MaxTokens:     1000,
		MinTokens:     600,
		OverlapTokens: 100,
	}.Version()

	enqueue("model-a", chunkingV1)
	enqueue("model-a", chunkingV1)
	enqueue("model-a", chunkingV2)
	enqueue("model-b", chunkingV1)

	var count int
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT count(*) FROM scheduled_jobs
		 WHERE user_id = $1 AND job_type = $2 AND payload->>'journal_id' = $3`,
		user.User.ID, job.TypeJournalEmbedding, entry.ID,
	).Scan(&count); err != nil {
		t.Fatalf("count backfill jobs: %v", err)
	}
	if count != 3 {
		t.Errorf("backfill jobs = %d, want 3 model-and-chunking-scoped jobs", count)
	}
}

func TestStaleJobWithExhaustedAttemptsFails(t *testing.T) {
	_, db := newAPI(t, testConfig())
	ctx := context.Background()

	jobID := uuid.NewString()
	if _, err := db.SQL.ExecContext(ctx,
		`INSERT INTO scheduled_jobs
		 (id, job_type, status, attempts, max_attempts, run_at, locked_at, locked_by)
		 VALUES ($1, 'test.stale', 'processing', 3, 3, now(), now() - interval '20 minutes', 'dead-worker')`,
		jobID,
	); err != nil {
		t.Fatalf("insert stale job: %v", err)
	}

	queue := job.NewQueue(db.Gorm)
	claimed, err := queue.Claim(ctx, "test-worker")
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if claimed != nil {
		t.Fatalf("claimed stale exhausted job %s", claimed.ID)
	}

	var status string
	var attempts int
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT status, attempts FROM scheduled_jobs WHERE id = $1`, jobID,
	).Scan(&status, &attempts); err != nil {
		t.Fatalf("load stale job: %v", err)
	}
	if status != job.StatusFailed || attempts != 3 {
		t.Errorf("stale job = (%s, %d), want (failed, 3)", status, attempts)
	}
}

func TestWorkerRetriesAndFailsPermanently(t *testing.T) {
	_, db := newAPI(t, testConfig())
	ctx := context.Background()

	queue := job.NewQueue(db.Gorm)
	if err := queue.Enqueue(ctx, &job.Job{JobType: "test.retry"}); err != nil {
		t.Fatalf("enqueue retry job: %v", err)
	}
	if err := queue.Enqueue(ctx, &job.Job{JobType: "test.fail"}); err != nil {
		t.Fatalf("enqueue fail job: %v", err)
	}

	worker := job.NewWorker(queue, map[string]job.Handler{
		"test.retry": job.HandlerFunc(func(context.Context, *job.Job) error { return ai.ErrRateLimited }),
		"test.fail":  job.HandlerFunc(func(context.Context, *job.Job) error { return ai.ErrInvalidRequest }),
	}, "test-worker", time.Millisecond, testLogger())

	processAllJobs(t, worker)

	var retryStatus string
	var retryAttempts int
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT status, attempts FROM scheduled_jobs WHERE job_type = 'test.retry'`,
	).Scan(&retryStatus, &retryAttempts); err != nil {
		t.Fatalf("load retry job: %v", err)
	}
	if retryStatus != job.StatusRetry || retryAttempts != 1 {
		t.Errorf("retry job = (%s, %d), want (retry, 1)", retryStatus, retryAttempts)
	}

	var failStatus string
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT status FROM scheduled_jobs WHERE job_type = 'test.fail'`,
	).Scan(&failStatus); err != nil {
		t.Fatalf("load failed job: %v", err)
	}
	if failStatus != job.StatusFailed {
		t.Errorf("failed job status = %s, want failed", failStatus)
	}
}

func mustCreateDraft(t *testing.T, router *gin.Engine, token, content string) journalPayload {
	t.Helper()

	result := createJournalAPI(t, router, token, uuidString(), map[string]any{
		"content": content,
		"status":  "draft",
	})
	if result.Status != http.StatusCreated {
		t.Fatalf("create draft = %d: %s", result.Status, result.Body)
	}
	return decodeJSON[journalEnvelope](t, result.Body).Data
}

func uuidString() string {
	return uuid.NewString()
}

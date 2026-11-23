package memory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/ridwanafazn/sela-server/internal/shared/ids"
)

// Repository persists personal memories and their sources.
type Repository struct {
	db *gorm.DB
}

// NewRepository creates the memory repository.
func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// Transaction runs fn in a database transaction.
func (r *Repository) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return r.db.WithContext(ctx).Transaction(fn)
}

// JournalForExtraction returns a journal for the extraction worker.
func (r *Repository) JournalForExtraction(ctx context.Context, journalID string) (*JournalSource, error) {
	var entry JournalSource
	if err := r.db.WithContext(ctx).Raw(
		`SELECT id, user_id, title, content, status, entry_date, deleted_at
		 FROM journals
		 WHERE id = ?`,
		journalID,
	).Scan(&entry).Error; err != nil {
		return nil, fmt.Errorf("load extraction journal: %w", err)
	}
	if entry.ID == "" {
		return nil, gorm.ErrRecordNotFound
	}
	return &entry, nil
}

// MessageForExtraction returns a message and its conversation state for the
// extraction worker.
func (r *Repository) MessageForExtraction(ctx context.Context, messageID string) (*MessageSource, error) {
	var message MessageSource
	if err := r.db.WithContext(ctx).Raw(
		`SELECT m.id, m.user_id, m.conversation_id, m.role, m.content, m.created_at,
		        c.deleted_at AS conversation_deleted_at
		 FROM messages m
		 JOIN conversations c ON c.id = m.conversation_id
		 WHERE m.id = ?`,
		messageID,
	).Scan(&message).Error; err != nil {
		return nil, fmt.Errorf("load extraction message: %w", err)
	}
	if message.ID == "" {
		return nil, gorm.ErrRecordNotFound
	}
	return &message, nil
}

// EligibleJournalIDs returns the subset of journal IDs owned by the user and
// eligible for extraction.
func (r *Repository) EligibleJournalIDs(ctx context.Context, userID string, journalIDs []string) (map[string]bool, error) {
	eligible := make(map[string]bool, len(journalIDs))
	if len(journalIDs) == 0 {
		return eligible, nil
	}

	var rows []string
	query := `SELECT id
	          FROM journals
	          WHERE user_id = ? AND status = 'active' AND deleted_at IS NULL
	            AND id IN (` + placeholders(len(journalIDs)) + `)`
	args := make([]any, 0, len(journalIDs)+1)
	args = append(args, userID)
	for _, id := range journalIDs {
		args = append(args, id)
	}
	if err := r.db.WithContext(ctx).Raw(query, args...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("validate journal sources: %w", err)
	}
	for _, id := range rows {
		eligible[id] = true
	}
	return eligible, nil
}

// EligibleMessageIDs returns the subset of user message IDs in non-deleted
// conversations.
func (r *Repository) EligibleMessageIDs(ctx context.Context, userID string, messageIDs []string) (map[string]bool, error) {
	eligible := make(map[string]bool, len(messageIDs))
	if len(messageIDs) == 0 {
		return eligible, nil
	}

	var rows []string
	query := `SELECT m.id
	          FROM messages m
	          JOIN conversations c ON c.id = m.conversation_id
	          WHERE m.user_id = ? AND m.role = 'user' AND c.deleted_at IS NULL
	            AND m.id IN (` + placeholders(len(messageIDs)) + `)`
	args := make([]any, 0, len(messageIDs)+1)
	args = append(args, userID)
	for _, id := range messageIDs {
		args = append(args, id)
	}
	if err := r.db.WithContext(ctx).Raw(query, args...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("validate message sources: %w", err)
	}
	for _, id := range rows {
		eligible[id] = true
	}
	return eligible, nil
}

// OwnedMemoryIDs returns the subset of memory IDs owned by the user.
func (r *Repository) OwnedMemoryIDs(ctx context.Context, userID string, memoryIDs []string) (map[string]bool, error) {
	owned := make(map[string]bool, len(memoryIDs))
	if len(memoryIDs) == 0 {
		return owned, nil
	}

	var rows []string
	query := `SELECT id FROM personal_memories
	          WHERE user_id = ? AND deleted_at IS NULL
	            AND id IN (` + placeholders(len(memoryIDs)) + `)`
	args := make([]any, 0, len(memoryIDs)+1)
	args = append(args, userID)
	for _, id := range memoryIDs {
		args = append(args, id)
	}
	if err := r.db.WithContext(ctx).Raw(query, args...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("validate memory conflicts: %w", err)
	}
	for _, id := range rows {
		owned[id] = true
	}
	return owned, nil
}

// FindByNormalizedContent returns the earliest matching non-deleted memory.
func (r *Repository) FindByNormalizedContent(ctx context.Context, userID, content string) (*Memory, error) {
	var memory Memory
	if err := r.db.WithContext(ctx).Raw(
		`SELECT id, user_id, content, category, sensitivity, status, confidence, source_count,
		        supersedes_memory_id, last_confirmed_at, created_at, updated_at, deleted_at
		 FROM personal_memories
		 WHERE user_id = ? AND deleted_at IS NULL
		   AND lower(regexp_replace(btrim(content), '\s+', ' ', 'g')) = lower(btrim(?))
		 ORDER BY CASE status
		            WHEN 'active' THEN 0
		            WHEN 'candidate' THEN 1
		            ELSE 2
		          END,
		          created_at
		 LIMIT 1`,
		userID, content,
	).Scan(&memory).Error; err != nil {
		return nil, fmt.Errorf("find duplicate memory: %w", err)
	}
	if memory.ID == "" {
		return nil, gorm.ErrRecordNotFound
	}
	return &memory, nil
}

// Create inserts a candidate memory, its first source, and any conflicts.
func (r *Repository) Create(ctx context.Context, memory *Memory, source SourceRef, conflicts []string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(
			`INSERT INTO personal_memories
			 (id, user_id, content, category, sensitivity, status, confidence, source_count,
			  supersedes_memory_id, last_confirmed_at, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?, NULL, ?, ?)`,
			memory.ID,
			memory.UserID,
			memory.Content,
			memory.Category,
			sensitivityOrNormal(memory.Sensitivity),
			memory.Status,
			memory.Confidence,
			memory.SupersedesMemoryID,
			memory.CreatedAt,
			memory.UpdatedAt,
		).Error; err != nil {
			return fmt.Errorf("insert memory: %w", err)
		}

		if _, err := r.addSourceTx(tx, memory.ID, source, memory.UpdatedAt); err != nil {
			return err
		}
		if err := r.addConflictsTx(tx, memory.ID, conflicts, memory.UpdatedAt); err != nil {
			return err
		}
		return r.refreshSourceCountTx(tx, memory.ID, memory.UpdatedAt)
	})
}

// AddSource attaches a provenance record to an existing memory when missing.
func (r *Repository) AddSource(ctx context.Context, memoryID string, source SourceRef, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		added, err := r.addSourceTx(tx, memoryID, source, now)
		if err != nil {
			return err
		}
		if !added {
			return nil
		}
		return r.refreshSourceCountTx(tx, memoryID, now)
	})
}

// MarkSensitive upgrades an existing memory when a sensitive source is merged
// into it. Sensitivity is never downgraded automatically.
func (r *Repository) MarkSensitive(ctx context.Context, memoryID string, now time.Time) error {
	return r.db.WithContext(ctx).Exec(
		`UPDATE personal_memories
		 SET sensitivity = 'sensitive', updated_at = ?
		 WHERE id = ? AND deleted_at IS NULL AND sensitivity <> 'sensitive'`,
		now, memoryID,
	).Error
}

// AddConflicts records conflict relations for an existing memory.
func (r *Repository) AddConflicts(ctx context.Context, memoryID string, conflicts []string, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return r.addConflictsTx(tx, memoryID, conflicts, now)
	})
}

func (r *Repository) addSourceTx(tx *gorm.DB, memoryID string, source SourceRef, now time.Time) (bool, error) {
	switch {
	case source.JournalID != nil:
		return r.addJournalSourceTx(tx, memoryID, *source.JournalID, now)
	case source.MessageID != nil:
		return r.addMessageSourceTx(tx, memoryID, *source.MessageID, now)
	default:
		return false, fmt.Errorf("memory source is empty")
	}
}

func (r *Repository) addJournalSourceTx(tx *gorm.DB, memoryID, journalID string, now time.Time) (bool, error) {
	id, err := ids.New()
	if err != nil {
		return false, err
	}

	result := tx.Exec(
		`INSERT INTO memory_sources (id, memory_id, journal_id, message_id, source_excerpt, created_at)
		 SELECT ?, ?, ?, NULL, NULL, ?
		 WHERE NOT EXISTS (
		   SELECT 1 FROM memory_sources WHERE memory_id = ? AND journal_id = ?
		 )`,
		id, memoryID, journalID, now, memoryID, journalID,
	)
	if result.Error != nil {
		return false, fmt.Errorf("insert memory source: %w", result.Error)
	}
	return result.RowsAffected > 0, nil
}

func (r *Repository) addMessageSourceTx(tx *gorm.DB, memoryID, messageID string, now time.Time) (bool, error) {
	id, err := ids.New()
	if err != nil {
		return false, err
	}

	result := tx.Exec(
		`INSERT INTO memory_sources (id, memory_id, journal_id, message_id, source_excerpt, created_at)
		 SELECT ?, ?, NULL, ?, NULL, ?
		 WHERE NOT EXISTS (
		   SELECT 1 FROM memory_sources WHERE memory_id = ? AND message_id = ?
		 )`,
		id, memoryID, messageID, now, memoryID, messageID,
	)
	if result.Error != nil {
		return false, fmt.Errorf("insert memory source: %w", result.Error)
	}
	return result.RowsAffected > 0, nil
}

func (r *Repository) addConflictsTx(tx *gorm.DB, memoryID string, conflicts []string, now time.Time) error {
	for _, conflictingID := range conflicts {
		if conflictingID == memoryID {
			continue
		}
		for _, pair := range [][2]string{
			{memoryID, conflictingID},
			{conflictingID, memoryID},
		} {
			id, err := ids.New()
			if err != nil {
				return err
			}
			if err := tx.Exec(
				`INSERT INTO memory_conflicts (id, memory_id, conflicting_memory_id, created_at)
				 VALUES (?, ?, ?, ?)
				 ON CONFLICT (memory_id, conflicting_memory_id) DO NOTHING`,
				id, pair[0], pair[1], now,
			).Error; err != nil {
				return fmt.Errorf("insert memory conflict: %w", err)
			}
		}
	}
	return nil
}

// Conflicts returns the IDs of memories that conflict with the given memory.
func (r *Repository) Conflicts(ctx context.Context, memoryID string) ([]string, error) {
	return r.conflictsTx(r.db.WithContext(ctx), memoryID)
}

func (r *Repository) conflictsTx(tx *gorm.DB, memoryID string) ([]string, error) {
	var ids []string
	if err := tx.Raw(
		`SELECT mc.conflicting_memory_id
		 FROM memory_conflicts mc
		 JOIN personal_memories pm ON pm.id = mc.conflicting_memory_id
		 WHERE mc.memory_id = ? AND pm.deleted_at IS NULL
		 ORDER BY mc.created_at, mc.conflicting_memory_id`,
		memoryID,
	).Scan(&ids).Error; err != nil {
		return nil, fmt.Errorf("load memory conflicts: %w", err)
	}
	return ids, nil
}

// CreateReplacement inserts a corrected memory, copies its sources and
// conflicts, and marks the original superseded.
func (r *Repository) CreateReplacement(ctx context.Context, replacement *Memory, originalID string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return r.CreateReplacementTx(tx, replacement, originalID)
	})
}

// CreateReplacementTx is the transactional form of CreateReplacement.
func (r *Repository) CreateReplacementTx(tx *gorm.DB, replacement *Memory, originalID string) error {
	if err := tx.Exec(
		`INSERT INTO personal_memories
		 (id, user_id, content, category, sensitivity, status, confidence, source_count,
		  supersedes_memory_id, last_confirmed_at, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?, ?)`,
		replacement.ID,
		replacement.UserID,
		replacement.Content,
		replacement.Category,
		sensitivityOrNormal(replacement.Sensitivity),
		replacement.Status,
		replacement.Confidence,
		originalID,
		replacement.LastConfirmedAt,
		replacement.CreatedAt,
		replacement.UpdatedAt,
	).Error; err != nil {
		return fmt.Errorf("insert replacement memory: %w", err)
	}

	if err := tx.Exec(
		`INSERT INTO memory_sources (id, memory_id, journal_id, message_id, source_excerpt, created_at)
		 SELECT gen_random_uuid(), ?, journal_id, message_id, source_excerpt, ?
		 FROM memory_sources
		 WHERE memory_id = ?`,
		replacement.ID, replacement.UpdatedAt, originalID,
	).Error; err != nil {
		return fmt.Errorf("copy memory sources: %w", err)
	}

	conflicts, err := r.conflictsTx(tx, originalID)
	if err != nil {
		return err
	}
	if err := r.addConflictsTx(tx, replacement.ID, conflicts, replacement.UpdatedAt); err != nil {
		return err
	}
	if err := tx.Exec(
		`DELETE FROM memory_conflicts
		 WHERE memory_id = ? OR conflicting_memory_id = ?`,
		originalID, originalID,
	).Error; err != nil {
		return fmt.Errorf("clear superseded memory conflicts: %w", err)
	}
	if err := r.refreshSourceCountTx(tx, replacement.ID, replacement.UpdatedAt); err != nil {
		return err
	}

	return tx.Exec(
		`UPDATE personal_memories
		 SET status = 'superseded', updated_at = ?
		 WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		replacement.UpdatedAt, originalID, replacement.UserID,
	).Error
}

func (r *Repository) refreshSourceCountTx(tx *gorm.DB, memoryID string, now time.Time) error {
	return tx.Exec(
		`UPDATE personal_memories m
		 SET source_count = `+eligibleSourceCountSQL+`,
		     updated_at = ?
		 WHERE m.id = ?`,
		now, memoryID,
	).Error
}

// Get returns one owned, non-deleted memory.
func (r *Repository) Get(ctx context.Context, userID, id string) (*Memory, error) {
	var memory Memory
	if err := r.db.WithContext(ctx).Raw(
		`SELECT id, user_id, content, category, sensitivity, status, confidence, source_count,
		        supersedes_memory_id, last_confirmed_at, created_at, updated_at, deleted_at
		 FROM personal_memories
		 WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		id, userID,
	).Scan(&memory).Error; err != nil {
		return nil, fmt.Errorf("get memory: %w", err)
	}
	if memory.ID == "" {
		return nil, gorm.ErrRecordNotFound
	}
	return &memory, nil
}

// GetForUpdate locks one owned, non-deleted memory.
func (r *Repository) GetForUpdate(tx *gorm.DB, userID, id string) (*Memory, error) {
	var memory Memory
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Raw(
		`SELECT id, user_id, content, category, sensitivity, status, confidence, source_count,
		        supersedes_memory_id, last_confirmed_at, created_at, updated_at, deleted_at
		 FROM personal_memories
		 WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		id, userID,
	).Scan(&memory).Error; err != nil {
		return nil, fmt.Errorf("lock memory: %w", err)
	}
	if memory.ID == "" {
		return nil, gorm.ErrRecordNotFound
	}
	return &memory, nil
}

// Save writes the mutable review fields inside a transaction.
func (r *Repository) Save(tx *gorm.DB, memory *Memory) error {
	return tx.Exec(
		`UPDATE personal_memories
		 SET content = ?, category = ?, status = ?, last_confirmed_at = ?, updated_at = ?
		 WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		memory.Content,
		memory.Category,
		memory.Status,
		memory.LastConfirmedAt,
		memory.UpdatedAt,
		memory.ID,
		memory.UserID,
	).Error
}

// SoftDelete marks a memory deleted.
func (r *Repository) SoftDelete(tx *gorm.DB, memory *Memory, now time.Time) error {
	if err := tx.Exec(
		`UPDATE personal_memories
		 SET status = 'deleted', deleted_at = ?, updated_at = ?
		 WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		now, now, memory.ID, memory.UserID,
	).Error; err != nil {
		return err
	}
	return tx.Exec(
		`UPDATE insight_evidence
		 SET source_deleted_at = ?
		 WHERE memory_id = ? AND source_deleted_at IS NULL`,
		now, memory.ID,
	).Error
}

// List returns up to limit+1 memories in stable order.
func (r *Repository) List(
	ctx context.Context,
	userID string,
	status, category string,
	afterUpdatedAt *time.Time,
	afterID string,
	limit int,
) ([]Memory, error) {
	query := `SELECT id, user_id, content, category, sensitivity, status, confidence, source_count,
	                 supersedes_memory_id, last_confirmed_at, created_at, updated_at, deleted_at
	          FROM personal_memories
	          WHERE user_id = ? AND deleted_at IS NULL AND status <> 'deleted'`
	args := []any{userID}

	if status != "" && status != "all" {
		query += ` AND status = ?`
		args = append(args, status)
	}
	if category != "" {
		query += ` AND category = ?`
		args = append(args, category)
	}
	if afterUpdatedAt != nil {
		query += ` AND (updated_at, id) < (?, ?::uuid)`
		args = append(args, *afterUpdatedAt, afterID)
	}

	query += ` ORDER BY updated_at DESC, id DESC LIMIT ?`
	args = append(args, limit+1)

	var memories []Memory
	if err := r.db.WithContext(ctx).Raw(query, args...).Scan(&memories).Error; err != nil {
		return nil, fmt.Errorf("list memories: %w", err)
	}
	return memories, nil
}

// Sources returns provenance rows for a memory.
func (r *Repository) Sources(ctx context.Context, memoryID string) ([]SourceView, error) {
	var sources []SourceView
	if err := r.db.WithContext(ctx).Raw(
		`SELECT ms.id,
		        CASE WHEN ms.journal_id IS NOT NULL THEN 'journal' ELSE 'message' END AS source_type,
		        COALESCE(ms.journal_id, ms.message_id) AS source_id,
		        COALESCE(j.entry_date::timestamptz, m.created_at) AS source_date,
		        ms.source_excerpt AS excerpt,
		        CASE
		          WHEN ms.journal_id IS NOT NULL THEN (j.id IS NULL OR j.deleted_at IS NOT NULL)
		          ELSE (m.id IS NULL OR c.deleted_at IS NOT NULL)
		        END AS source_deleted
		 FROM memory_sources ms
		 LEFT JOIN journals j ON j.id = ms.journal_id
		 LEFT JOIN messages m ON m.id = ms.message_id
		 LEFT JOIN conversations c ON c.id = m.conversation_id
		 WHERE ms.memory_id = ?
		 ORDER BY ms.created_at, ms.id`,
		memoryID,
	).Scan(&sources).Error; err != nil {
		return nil, fmt.Errorf("list memory sources: %w", err)
	}
	return sources, nil
}

// RetrievalCandidates returns memories eligible for Companion context.
func (r *Repository) RetrievalCandidates(ctx context.Context, userID string, limit int) ([]RetrievedMemory, error) {
	var memories []RetrievedMemory
	if err := r.db.WithContext(ctx).Raw(
		`SELECT id, content, category, sensitivity, status, COALESCE(confidence, 0) AS confidence, updated_at
		 FROM personal_memories m
		 WHERE m.user_id = ? AND m.deleted_at IS NULL
		   AND m.status IN ('active', 'candidate')
		   AND (
		     m.sensitivity = 'normal'
		     OR EXISTS (
		       SELECT 1 FROM memory_consents mc
		       WHERE mc.user_id = m.user_id
		         AND mc.scope = 'sensitive_memory'
		         AND mc.granted = true
		         AND mc.revoked_at IS NULL
		     )
		   )
		   AND (
		     m.status = 'active'
		     OR EXISTS (
		       SELECT 1 FROM memory_sources ms
		       LEFT JOIN journals j ON j.id = ms.journal_id
		       LEFT JOIN messages msg ON msg.id = ms.message_id
		       LEFT JOIN conversations c ON c.id = msg.conversation_id
		       WHERE ms.memory_id = m.id
		         AND (
		           (ms.journal_id IS NOT NULL AND j.status = 'active' AND j.deleted_at IS NULL)
		           OR (ms.message_id IS NOT NULL AND msg.id IS NOT NULL AND c.deleted_at IS NULL)
		         )
		     )
		   )
		 ORDER BY (m.status = 'active') DESC, confidence DESC NULLS LAST, m.updated_at DESC
		 LIMIT ?`,
		userID, limit,
	).Scan(&memories).Error; err != nil {
		return nil, fmt.Errorf("load memory retrieval candidates: %w", err)
	}
	return memories, nil
}

// MemoryForEmbedding returns the current content and version metadata for one
// memory. It is used by the embedding worker.
func (r *Repository) MemoryForEmbedding(ctx context.Context, memoryID string) (*Memory, error) {
	var memory Memory
	if err := r.db.WithContext(ctx).Raw(
		`SELECT id, user_id, content, category, sensitivity, status, confidence,
		        source_count, supersedes_memory_id, last_confirmed_at, created_at,
		        updated_at, deleted_at
		 FROM personal_memories
		 WHERE id = ? AND deleted_at IS NULL`,
		memoryID,
	).Scan(&memory).Error; err != nil {
		return nil, fmt.Errorf("load memory for embedding: %w", err)
	}
	if memory.ID == "" {
		return nil, gorm.ErrRecordNotFound
	}
	return &memory, nil
}

// UpsertMemoryEmbedding stores one vector keyed by memory and model. The
// content hash prevents a stale vector from being paired with newer content.
func (r *Repository) UpsertMemoryEmbedding(ctx context.Context, memoryID, userID, model, content, vector string) error {
	id, err := ids.New()
	if err != nil {
		return err
	}
	if err := r.db.WithContext(ctx).Exec(
		`INSERT INTO memory_embeddings
		 (id, user_id, memory_id, embedding_model, content_hash, embedding, created_at)
		 VALUES (?, ?, ?, ?, md5(?), ?::vector, now())
		 ON CONFLICT (memory_id, embedding_model) DO UPDATE
		 SET embedding = EXCLUDED.embedding,
		     content_hash = EXCLUDED.content_hash,
		     created_at = EXCLUDED.created_at
		 WHERE memory_embeddings.content_hash IS DISTINCT FROM EXCLUDED.content_hash`,
		id, userID, memoryID, model, content, vector,
	).Error; err != nil {
		return fmt.Errorf("upsert memory embedding: %w", err)
	}
	return nil
}

// HybridRetrievalCandidates ranks eligible memories in SQL using full-text
// rank, vector similarity, recency, confidence, and status.
func (r *Repository) HybridRetrievalCandidates(
	ctx context.Context,
	userID, textQuery, vector, model string,
	limit int,
) ([]RetrievedMemory, error) {
	var memories []RetrievedMemory
	if err := r.db.WithContext(ctx).Raw(
		`WITH q AS (SELECT ?::vector AS v),
		 base AS (
		   SELECT m.id, m.content, m.category, m.sensitivity, m.status,
		          COALESCE(m.confidence, 0) AS confidence, m.updated_at,
		          ts_rank_cd(m.search_vector, websearch_to_tsquery('simple', ?)) AS text_score,
		          CASE
		            WHEN me.embedding IS NULL THEN 0
		            ELSE GREATEST(0, LEAST(1, 1 - (me.embedding <=> q.v)))
		          END AS vector_score
		   FROM personal_memories m
		   CROSS JOIN q
		   LEFT JOIN memory_embeddings me
		     ON me.memory_id = m.id
		     AND me.embedding_model = ?
		     AND me.content_hash = md5(m.content)
		   WHERE m.user_id = ? AND m.deleted_at IS NULL
		     AND m.status IN ('active', 'candidate')
		     AND (
		       m.sensitivity = 'normal'
		       OR EXISTS (
		         SELECT 1 FROM memory_consents mc
		         WHERE mc.user_id = m.user_id
		           AND mc.scope = 'sensitive_memory'
		           AND mc.granted = true
		           AND mc.revoked_at IS NULL
		       )
		     )
		     AND (
		       m.status = 'active'
		       OR EXISTS (
		         SELECT 1 FROM memory_sources ms
		         LEFT JOIN journals j ON j.id = ms.journal_id
		         LEFT JOIN messages msg ON msg.id = ms.message_id
		         LEFT JOIN conversations c ON c.id = msg.conversation_id
		         WHERE ms.memory_id = m.id
		           AND (
		             (ms.journal_id IS NOT NULL AND j.status = 'active' AND j.deleted_at IS NULL)
		             OR (ms.message_id IS NOT NULL AND msg.id IS NOT NULL AND c.deleted_at IS NULL)
		           )
		       )
		     )
		 ),
		 normalized AS (
		   SELECT base.*,
		          COALESCE(text_score / NULLIF(MAX(text_score) OVER (), 0), 0) AS text_norm
		   FROM base
		 ),
		 ranked AS (
		   SELECT normalized.*,
		          0.55 * vector_score
		          + 0.35 * text_norm
		          + 0.10 * POWER(0.5, GREATEST(0, EXTRACT(EPOCH FROM (now() - updated_at)) / 86400) / 90)
		          + CASE WHEN status = 'active' THEN 0.10 ELSE -0.05 END
		          + confidence * 0.05 AS score
		   FROM normalized
		 )
		 SELECT id, content, category, sensitivity, status, confidence, updated_at,
		        score, vector_score, text_score
		 FROM ranked
		 WHERE vector_score >= 0.35 OR text_score > 0
		 ORDER BY score DESC, updated_at DESC, id DESC
		 LIMIT ?`,
		vector, textQuery, model, userID, limit,
	).Scan(&memories).Error; err != nil {
		return nil, fmt.Errorf("hybrid memory candidates: %w", err)
	}
	return memories, nil
}

// EmbeddingBackfillTarget identifies one memory that needs an embedding job.
type EmbeddingBackfillTarget struct {
	ID      string
	UserID  string
	Content string
}

// EmbeddingBackfillTargets pages non-deleted active and candidate memories.
func (r *Repository) EmbeddingBackfillTargets(ctx context.Context, afterID string, limit int) ([]EmbeddingBackfillTarget, error) {
	var targets []EmbeddingBackfillTarget
	query := `SELECT id, user_id, content FROM personal_memories
	          WHERE deleted_at IS NULL AND status IN ('active', 'candidate')`
	args := []any{}
	if afterID != "" {
		query += ` AND id > ?::uuid`
		args = append(args, afterID)
	}
	query += ` ORDER BY id LIMIT ?`
	args = append(args, limit)
	if err := r.db.WithContext(ctx).Raw(query, args...).Scan(&targets).Error; err != nil {
		return nil, fmt.Errorf("memory embedding backfill targets: %w", err)
	}
	return targets, nil
}

// GetConsent returns one scoped consent record.
func (r *Repository) GetConsent(ctx context.Context, userID, scope string) (*Consent, error) {
	var consent Consent
	if err := r.db.WithContext(ctx).Raw(
		`SELECT id, user_id, scope, granted, granted_at, revoked_at, created_at, updated_at
		 FROM memory_consents
		 WHERE user_id = ? AND scope = ?`,
		userID, scope,
	).Scan(&consent).Error; err != nil {
		return nil, fmt.Errorf("get memory consent: %w", err)
	}
	if consent.ID == "" {
		return nil, gorm.ErrRecordNotFound
	}
	return &consent, nil
}

// UpsertConsent creates or updates a scoped consent record.
func (r *Repository) UpsertConsent(ctx context.Context, consent *Consent) error {
	return r.db.WithContext(ctx).Exec(
		`INSERT INTO memory_consents
		 (id, user_id, scope, granted, granted_at, revoked_at, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (user_id, scope) DO UPDATE SET
		   granted = EXCLUDED.granted,
		   granted_at = CASE
		     WHEN EXCLUDED.granted THEN EXCLUDED.granted_at
		     ELSE memory_consents.granted_at
		   END,
		   revoked_at = CASE
		     WHEN EXCLUDED.granted THEN NULL
		     ELSE EXCLUDED.revoked_at
		   END,
		   updated_at = EXCLUDED.updated_at`,
		consent.ID,
		consent.UserID,
		consent.Scope,
		consent.Granted,
		consent.GrantedAt,
		consent.RevokedAt,
		consent.CreatedAt,
		consent.UpdatedAt,
	).Error
}

// HasSensitiveMemoryConsent reports whether the user has active consent for
// sensitive memory storage and retrieval.
func (r *Repository) HasSensitiveMemoryConsent(ctx context.Context, userID string) (bool, error) {
	var granted bool
	err := r.db.WithContext(ctx).Raw(
		`SELECT granted
		 FROM memory_consents
		 WHERE user_id = ? AND scope = 'sensitive_memory'
		   AND granted = true AND revoked_at IS NULL`,
		userID,
	).Row().Scan(&granted)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check sensitive memory consent: %w", err)
	}
	return granted, nil
}

func sensitivityOrNormal(value string) string {
	if value == SensitivitySensitive {
		return SensitivitySensitive
	}
	return SensitivityNormal
}

func placeholders(count int) string {
	if count <= 0 {
		return "NULL"
	}
	return strings.TrimSuffix(strings.Repeat("?,", count), ",")
}

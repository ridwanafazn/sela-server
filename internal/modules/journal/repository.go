package journal

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/ridwanafazn/sela-server/internal/shared/ids"
)

// Repository persists journals and idempotency records.
type Repository struct {
	db *gorm.DB
}

// NewRepository creates the journal repository.
func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// Transaction runs fn inside a database transaction.
func (r *Repository) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return r.db.WithContext(ctx).Transaction(fn)
}

// ProfileTimezone returns the user's timezone, or an empty string when no
// profile exists.
func (r *Repository) ProfileTimezone(ctx context.Context, userID string) (string, error) {
	var timezone string
	err := r.db.WithContext(ctx).Raw(
		`SELECT timezone FROM profiles WHERE user_id = ?`, userID,
	).Row().Scan(&timezone)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("load profile timezone: %w", err)
	}
	return timezone, nil
}

// ClaimIdempotency inserts the key when unused. It reports whether this
// request won the claim.
func (r *Repository) ClaimIdempotency(tx *gorm.DB, record *IdempotencyRecord) (bool, error) {
	result := tx.Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: "user_id"},
			{Name: "endpoint"},
			{Name: "key"},
		},
		DoNothing: true,
	}).Create(record)

	return result.RowsAffected == 1, result.Error
}

// IdempotencyRecord loads the stored record for a key.
func (r *Repository) IdempotencyRecord(tx *gorm.DB, userID, endpoint, key string) (*IdempotencyRecord, error) {
	var record IdempotencyRecord
	if err := tx.Where("user_id = ? AND endpoint = ? AND key = ?", userID, endpoint, key).
		Take(&record).Error; err != nil {
		return nil, err
	}
	return &record, nil
}

// CompleteIdempotency stores the replayable response.
func (r *Repository) CompleteIdempotency(tx *gorm.DB, id string, status int, body []byte) error {
	return tx.Exec(
		`UPDATE idempotency_keys SET response_status = ?, response_body = ?::jsonb WHERE id = ?`,
		status, string(body), id,
	).Error
}

// Create inserts a journal inside the supplied transaction.
func (r *Repository) Create(tx *gorm.DB, journal *Journal) error {
	return tx.Exec(
		`INSERT INTO journals
		 (id, user_id, title, content, entry_date, status, version, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?::date, ?, ?, ?, ?)`,
		journal.ID,
		journal.UserID,
		journal.Title,
		journal.Content,
		journal.EntryDate.Format("2006-01-02"),
		journal.Status,
		journal.Version,
		journal.CreatedAt,
		journal.UpdatedAt,
	).Error
}

// Get returns one owned, non-deleted journal.
func (r *Repository) Get(ctx context.Context, userID, id string) (*Journal, error) {
	var journal Journal
	if err := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ? AND deleted_at IS NULL", id, userID).
		Take(&journal).Error; err != nil {
		return nil, err
	}
	return &journal, nil
}

// GetForUpdate locks one owned, non-deleted journal.
func (r *Repository) GetForUpdate(tx *gorm.DB, userID, id string) (*Journal, error) {
	var journal Journal
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND user_id = ? AND deleted_at IS NULL", id, userID).
		Take(&journal).Error; err != nil {
		return nil, err
	}
	return &journal, nil
}

// List returns up to limit+1 journals in stable order.
func (r *Repository) List(ctx context.Context, userID string, filter ListFilter, afterDate *time.Time, afterID string) ([]Journal, error) {
	query := `SELECT id, user_id, title, content, entry_date, status, version, created_at, updated_at
	          FROM journals
	          WHERE user_id = ? AND deleted_at IS NULL`
	args := []any{userID}

	if filter.Status != "" {
		query += ` AND status = ?`
		args = append(args, filter.Status)
	}
	if filter.From != nil {
		query += ` AND entry_date >= ?::date`
		args = append(args, filter.From.Format("2006-01-02"))
	}
	if filter.To != nil {
		query += ` AND entry_date <= ?::date`
		args = append(args, filter.To.Format("2006-01-02"))
	}
	if filter.Query != "" {
		query += ` AND search_vector @@ websearch_to_tsquery('simple', ?)`
		args = append(args, filter.Query)
	}
	if afterDate != nil {
		query += ` AND (entry_date, id) < (?::date, ?::uuid)`
		args = append(args, afterDate.Format("2006-01-02"), afterID)
	}

	query += ` ORDER BY entry_date DESC, id DESC LIMIT ?`
	args = append(args, filter.Limit+1)

	var journals []Journal
	if err := r.db.WithContext(ctx).Raw(query, args...).Scan(&journals).Error; err != nil {
		return nil, fmt.Errorf("list journals: %w", err)
	}

	return journals, nil
}

// Changes returns up to limit+1 journal records, including tombstones, in
// updated_at/id order for offline synchronization.
func (r *Repository) Changes(
	ctx context.Context,
	userID string,
	afterUpdatedAt *time.Time,
	afterID string,
	limit int,
) ([]Journal, error) {
	query := `SELECT id, user_id, title, content, entry_date, status, version,
	                 created_at, updated_at, deleted_at
	          FROM journals
	          WHERE user_id = ?`
	args := []any{userID}

	if afterUpdatedAt != nil {
		query += ` AND (updated_at, id) > (?::timestamptz, ?::uuid)`
		args = append(args, *afterUpdatedAt, afterID)
	}

	query += ` ORDER BY updated_at ASC, id ASC LIMIT ?`
	args = append(args, limit+1)

	var journals []Journal
	if err := r.db.WithContext(ctx).Raw(query, args...).Scan(&journals).Error; err != nil {
		return nil, fmt.Errorf("list journal changes: %w", err)
	}
	return journals, nil
}

// ActiveForBackfill returns active journals after the given ID for derived-work
// regeneration. Content stays in memory only long enough to compute its hash.
func (r *Repository) ActiveForBackfill(ctx context.Context, afterID string, limit int) ([]BackfillTarget, error) {
	query := `SELECT id, user_id, content
	          FROM journals
	          WHERE status = 'active' AND deleted_at IS NULL`
	args := []any{}
	if afterID != "" {
		query += ` AND id > ?::uuid`
		args = append(args, afterID)
	}
	query += ` ORDER BY id LIMIT ?`
	args = append(args, limit)

	var targets []BackfillTarget
	if err := r.db.WithContext(ctx).Raw(query, args...).Scan(&targets).Error; err != nil {
		return nil, fmt.Errorf("list backfill journals: %w", err)
	}
	return targets, nil
}

// SaveTx writes the mutable journal fields and the current version.
func (r *Repository) SaveTx(tx *gorm.DB, journal *Journal) error {
	return tx.Exec(
		`UPDATE journals
		 SET title = ?, content = ?, entry_date = ?::date, status = ?, version = ?, updated_at = ?
		 WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		journal.Title,
		journal.Content,
		journal.EntryDate.Format("2006-01-02"),
		journal.Status,
		journal.Version,
		journal.UpdatedAt,
		journal.ID,
		journal.UserID,
	).Error
}

// SoftDeleteTx marks a journal deleted and advances its version.
func (r *Repository) SoftDeleteTx(tx *gorm.DB, id, userID string, version int, now time.Time) error {
	if err := tx.Exec(
		`UPDATE journals
		 SET deleted_at = ?, version = ?, updated_at = ?
		 WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		now, version, now, id, userID,
	).Error; err != nil {
		return err
	}
	if err := tx.Exec(
		`UPDATE insight_evidence
		 SET source_deleted_at = ?
		 WHERE journal_id = ? AND source_deleted_at IS NULL`,
		now, id,
	).Error; err != nil {
		return err
	}
	return tx.Exec(
		`DELETE FROM journal_analyses WHERE journal_id = ? AND user_id = ?`,
		id, userID,
	).Error
}

// GetByIDForProcessing returns a journal for the worker, including
// soft-deleted rows.
func (r *Repository) GetByIDForProcessing(ctx context.Context, id string) (*Journal, error) {
	var journal Journal
	if err := r.db.WithContext(ctx).Where("id = ?", id).Take(&journal).Error; err != nil {
		return nil, err
	}
	return &journal, nil
}

// DeleteEmbeddingsTx removes derived vectors for a journal inside a
// transaction.
func (r *Repository) DeleteEmbeddingsTx(tx *gorm.DB, journalID string) error {
	return tx.Exec(`DELETE FROM journal_embeddings WHERE journal_id = ?`, journalID).Error
}

// DeleteEmbeddings removes derived vectors for a journal.
func (r *Repository) DeleteEmbeddings(ctx context.Context, journalID string) error {
	return r.db.WithContext(ctx).Exec(`DELETE FROM journal_embeddings WHERE journal_id = ?`, journalID).Error
}

// ReplaceEmbeddings atomically replaces all vectors for a journal.
func (r *Repository) ReplaceEmbeddings(
	ctx context.Context,
	journalID, userID string,
	journalVersion int,
	chunkingVersion string,
	chunks []Chunk,
	vectors [][]float32,
	model string,
) error {
	if len(chunks) != len(vectors) {
		return fmt.Errorf("embedding count mismatch: %d chunks, %d vectors", len(chunks), len(vectors))
	}

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var (
			currentVersion int
			currentStatus  string
			deletedAt      *time.Time
		)
		err := tx.Raw(
			`SELECT version, status, deleted_at
			 FROM journals
			 WHERE id = ?
			 FOR UPDATE`,
			journalID,
		).Row().Scan(&currentVersion, &currentStatus, &deletedAt)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrEmbeddingStale
		}
		if err != nil {
			return fmt.Errorf("lock journal for embeddings: %w", err)
		}
		if currentVersion != journalVersion || currentStatus != "active" || deletedAt != nil {
			return ErrEmbeddingStale
		}

		if err := r.DeleteEmbeddingsTx(tx, journalID); err != nil {
			return err
		}

		now := time.Now().UTC()
		for index, chunk := range chunks {
			id, err := ids.New()
			if err != nil {
				return err
			}

			if err := tx.Exec(
				`INSERT INTO journal_embeddings
				 (id, journal_id, user_id, chunk_index, start_offset, end_offset,
				  content_hash, embedding, embedding_model, journal_version,
				  chunking_version, created_at)
				 VALUES (?, ?, ?, ?, ?, ?, ?, ?::vector, ?, ?, ?, ?)`,
				id, journalID, userID, chunk.Index, chunk.StartOffset, chunk.EndOffset,
				chunk.ContentHash, vectorString(vectors[index]), model, journalVersion,
				chunkingVersion, now,
			).Error; err != nil {
				return err
			}
		}

		return nil
	})
}

// TextCandidates returns full-text search candidates for retrieval.
func (r *Repository) TextCandidates(ctx context.Context, userID, query string, limit int) ([]Candidate, error) {
	return r.TextCandidatesBetween(ctx, userID, query, nil, nil, limit)
}

// TextCandidatesBetween returns full-text search candidates within an optional
// half-open entry-date range.
func (r *Repository) TextCandidatesBetween(
	ctx context.Context,
	userID, query string,
	from, to *time.Time,
	limit int,
) ([]Candidate, error) {
	statement := `SELECT j.id AS journal_id, j.title, j.content, j.entry_date,
		        -1 AS chunk_index, 0 AS start_offset, 0 AS end_offset,
		        ts_rank_cd(j.search_vector, websearch_to_tsquery('simple', ?)) AS score
		 FROM journals j
		 WHERE j.user_id = ? AND j.status = 'active' AND j.deleted_at IS NULL
		   AND j.search_vector @@ websearch_to_tsquery('simple', ?)`
	args := []any{query, userID, query}
	if from != nil {
		statement += ` AND j.entry_date >= ?`
		args = append(args, *from)
	}
	if to != nil {
		statement += ` AND j.entry_date < ?`
		args = append(args, *to)
	}
	statement += ` ORDER BY score DESC LIMIT ?`
	args = append(args, limit)

	var candidates []Candidate
	if err := r.db.WithContext(ctx).Raw(statement, args...).Scan(&candidates).Error; err != nil {
		return nil, fmt.Errorf("text candidates: %w", err)
	}
	return candidates, nil
}

// VectorCandidates returns semantic candidates for the active embedding
// model, keeping the best-scoring chunk per journal before applying the limit.
// Embeddings must match the current journal version and chunking version.
func (r *Repository) VectorCandidates(ctx context.Context, userID, vector, model, chunkingVersion string, limit int) ([]Candidate, error) {
	return r.VectorCandidatesBetween(ctx, userID, vector, model, chunkingVersion, nil, nil, limit)
}

// VectorCandidatesBetween returns semantic candidates within an optional
// half-open entry-date range.
func (r *Repository) VectorCandidatesBetween(
	ctx context.Context,
	userID, vector, model, chunkingVersion string,
	from, to *time.Time,
	limit int,
) ([]Candidate, error) {
	statement := `WITH q AS (SELECT ?::vector AS v),
		 ranked AS (
		   SELECT j.id AS journal_id, j.title, j.content, j.entry_date,
		          je.chunk_index, je.start_offset, je.end_offset,
		          1 - (je.embedding <=> q.v) AS score,
		          ROW_NUMBER() OVER (
		            PARTITION BY j.id
		            ORDER BY je.embedding <=> q.v, je.chunk_index
		          ) AS rn
		   FROM journal_embeddings je
		   JOIN journals j ON j.id = je.journal_id
		   CROSS JOIN q
		   WHERE je.user_id = ? AND j.user_id = ?
		     AND je.embedding_model = ?
		     AND je.journal_version = j.version
		     AND je.chunking_version = ?
		     AND j.status = 'active' AND j.deleted_at IS NULL`
	args := []any{vector, userID, userID, model, chunkingVersion}
	if from != nil {
		statement += ` AND j.entry_date >= ?`
		args = append(args, *from)
	}
	if to != nil {
		statement += ` AND j.entry_date < ?`
		args = append(args, *to)
	}
	statement += ` )
		 SELECT journal_id, title, content, entry_date,
		        chunk_index, start_offset, end_offset, score
		 FROM ranked
		 WHERE rn = 1
		 ORDER BY score DESC, journal_id
		 LIMIT ?`
	args = append(args, limit)

	var candidates []Candidate
	if err := r.db.WithContext(ctx).Raw(statement, args...).Scan(&candidates).Error; err != nil {
		return nil, fmt.Errorf("vector candidates: %w", err)
	}
	return candidates, nil
}

// DateCandidates returns active journals inside a half-open date range. It is
// used for temporal queries, where the entry date is the primary signal.
func (r *Repository) DateCandidates(ctx context.Context, userID string, from, to time.Time, limit int) ([]Candidate, error) {
	var candidates []Candidate
	if err := r.db.WithContext(ctx).Raw(
		`SELECT j.id AS journal_id, j.title, j.content, j.entry_date,
		        -1 AS chunk_index, 0 AS start_offset, 0 AS end_offset,
		        1.0 AS score
		 FROM journals j
		 WHERE j.user_id = ? AND j.status = 'active' AND j.deleted_at IS NULL
		   AND j.entry_date >= ? AND j.entry_date < ?
		 ORDER BY j.entry_date DESC, j.id
		 LIMIT ?`,
		userID, from, to, limit,
	).Scan(&candidates).Error; err != nil {
		return nil, fmt.Errorf("date candidates: %w", err)
	}
	return candidates, nil
}

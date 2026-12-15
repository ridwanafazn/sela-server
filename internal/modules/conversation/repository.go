package conversation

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

// Repository persists conversations, messages, and idempotency records.
type Repository struct {
	db *gorm.DB
}

// NewRepository creates the conversation repository.
func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// Transaction runs fn in a database transaction.
func (r *Repository) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return r.db.WithContext(ctx).Transaction(fn)
}

// CreateConversation inserts a conversation.
func (r *Repository) CreateConversation(ctx context.Context, conversation *Conversation) error {
	return r.db.WithContext(ctx).Create(conversation).Error
}

// GetConversation returns one owned, non-deleted conversation.
func (r *Repository) GetConversation(ctx context.Context, userID, id string) (*Conversation, error) {
	var conversation Conversation
	if err := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ? AND deleted_at IS NULL", id, userID).
		Take(&conversation).Error; err != nil {
		return nil, err
	}
	return &conversation, nil
}

// ListConversations returns up to limit+1 conversations in stable order.
func (r *Repository) ListConversations(ctx context.Context, userID string, after *time.Time, afterID string, limit int) ([]Conversation, error) {
	// The preview is read, not stored, so it follows edits and deletes.
	query := `SELECT id, user_id, title, created_at, updated_at,
	                 (SELECT left(m.content, 120) FROM messages m
	                  WHERE m.conversation_id = conversations.id AND m.role = 'user'
	                  ORDER BY m.created_at, m.id LIMIT 1) AS preview
	          FROM conversations
	          WHERE user_id = ? AND deleted_at IS NULL`
	args := []any{userID}

	if after != nil {
		query += ` AND (updated_at, id) < (?, ?::uuid)`
		args = append(args, *after, afterID)
	}

	query += ` ORDER BY updated_at DESC, id DESC LIMIT ?`
	args = append(args, limit+1)

	var conversations []Conversation
	if err := r.db.WithContext(ctx).Raw(query, args...).Scan(&conversations).Error; err != nil {
		return nil, fmt.Errorf("list conversations: %w", err)
	}
	return conversations, nil
}

// FirstMessages returns the start of a chat, oldest first.
func (r *Repository) FirstMessages(ctx context.Context, conversationID string, limit int) ([]Message, error) {
	var messages []Message
	if err := r.db.WithContext(ctx).Raw(
		`SELECT role, content FROM messages WHERE conversation_id = ? ORDER BY created_at, id LIMIT ?`,
		conversationID, limit,
	).Scan(&messages).Error; err != nil {
		return nil, fmt.Errorf("load first messages: %w", err)
	}
	return messages, nil
}

// NameUnnamedConversation sets the title only while there is none, so a name
// typed meanwhile wins. The chat keeps its place in the list.
func (r *Repository) NameUnnamedConversation(ctx context.Context, userID, id, title string) error {
	if err := r.db.WithContext(ctx).Exec(
		`UPDATE conversations SET title = ?
		 WHERE id = ? AND user_id = ? AND deleted_at IS NULL AND coalesce(trim(title), '') = ''`,
		title, id, userID,
	).Error; err != nil {
		return fmt.Errorf("name conversation: %w", err)
	}
	return nil
}

// UpdateConversationTitle updates one owned conversation title.
func (r *Repository) UpdateConversationTitle(ctx context.Context, userID, id, title string, now time.Time) (*Conversation, error) {
	result := r.db.WithContext(ctx).Exec(
		`UPDATE conversations
		 SET title = ?, updated_at = ?
		 WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		title, now, id, userID,
	)
	if result.Error != nil {
		return nil, fmt.Errorf("rename conversation: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return r.GetConversation(ctx, userID, id)
}

// SoftDeleteConversationTx marks a conversation deleted inside a transaction.
func (r *Repository) SoftDeleteConversationTx(tx *gorm.DB, userID, id string, now time.Time) (bool, error) {
	result := tx.Exec(
		`UPDATE conversations
		 SET deleted_at = ?, updated_at = ?
		 WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		now, now, id, userID,
	)
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected == 0 {
		return false, nil
	}
	if err := tx.Exec(
		`UPDATE insight_evidence e
		 SET source_deleted_at = ?
		 FROM messages m
		 WHERE e.message_id = m.id
		   AND m.conversation_id = ?
		   AND e.source_deleted_at IS NULL`,
		now, id,
	).Error; err != nil {
		return false, err
	}
	return true, nil
}

// CreateMessageTx inserts a message inside a transaction. It reports whether
// the row was inserted; false means the idempotency key already existed.
func (r *Repository) CreateMessageTx(tx *gorm.DB, message *Message) (bool, error) {
	result := tx.Exec(
		`INSERT INTO messages
		 (id, conversation_id, user_id, role, content, idempotency_key, metadata, created_at)
		 VALUES (?, ?, ?, ?, ?, ?::uuid, ?::jsonb, ?)
		 ON CONFLICT (conversation_id, idempotency_key) DO NOTHING`,
		message.ID,
		message.ConversationID,
		message.UserID,
		message.Role,
		message.Content,
		message.IdempotencyKey,
		nullableJSON(message.Metadata),
		message.CreatedAt,
	)
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected > 0, nil
}

// FindMessageByIdempotencyKey loads a previously persisted user message.
func (r *Repository) FindMessageByIdempotencyKey(tx *gorm.DB, conversationID, key string) (*Message, error) {
	var message Message
	if err := tx.Where("conversation_id = ? AND idempotency_key = ?", conversationID, key).
		Take(&message).Error; err != nil {
		return nil, err
	}
	return &message, nil
}

// ListMessages returns up to limit+1 messages in descending order.
func (r *Repository) ListMessages(ctx context.Context, conversationID string, before *time.Time, beforeID string, limit int) ([]Message, error) {
	query := `SELECT id, conversation_id, user_id, role, content, metadata, created_at
	          FROM messages
	          WHERE conversation_id = ?`
	args := []any{conversationID}

	if before != nil {
		query += ` AND (created_at, id) < (?, ?::uuid)`
		args = append(args, *before, beforeID)
	}

	query += ` ORDER BY created_at DESC, id DESC LIMIT ?`
	args = append(args, limit+1)

	var messages []Message
	if err := r.db.WithContext(ctx).Raw(query, args...).Scan(&messages).Error; err != nil {
		return nil, fmt.Errorf("list messages: %w", err)
	}
	return messages, nil
}

// RecentMessages returns the newest messages in descending order.
func (r *Repository) RecentMessages(ctx context.Context, conversationID string, limit int) ([]Message, error) {
	var messages []Message
	if err := r.db.WithContext(ctx).Raw(
		`SELECT id, conversation_id, user_id, role, content, created_at
		 FROM messages
		 WHERE conversation_id = ?
		 ORDER BY created_at DESC, id DESC
		 LIMIT ?`,
		conversationID, limit,
	).Scan(&messages).Error; err != nil {
		return nil, fmt.Errorf("recent messages: %w", err)
	}
	return messages, nil
}

// MessagesBefore returns the newest messages older than a position, in
// descending order.
func (r *Repository) MessagesBefore(ctx context.Context, conversationID string, before time.Time, beforeID string, limit int) ([]Message, error) {
	var messages []Message
	if err := r.db.WithContext(ctx).Raw(
		`SELECT id, conversation_id, user_id, role, content, created_at
		 FROM messages
		 WHERE conversation_id = ? AND (created_at, id) < (?, ?::uuid)
		 ORDER BY created_at DESC, id DESC
		 LIMIT ?`,
		conversationID, before, beforeID, limit,
	).Scan(&messages).Error; err != nil {
		return nil, fmt.Errorf("messages before: %w", err)
	}
	return messages, nil
}

// SummaryBefore returns the newest summary that ends before a moment.
func (r *Repository) SummaryBefore(ctx context.Context, conversationID string, before time.Time) (*ConversationSummary, error) {
	var summary ConversationSummary
	if err := r.db.WithContext(ctx).Raw(
		`SELECT id, summary FROM conversation_summaries
		 WHERE conversation_id = ? AND through_created_at < ?
		 ORDER BY created_at DESC, id DESC
		 LIMIT 1`,
		conversationID, before,
	).Scan(&summary).Error; err != nil {
		return nil, fmt.Errorf("load earlier conversation summary: %w", err)
	}
	if summary.ID == "" {
		return nil, nil
	}
	return &summary, nil
}

// MemoriesOnlyFrom returns which of memoryIDs have no source besides messages
// of this conversation at or after a position.
func (r *Repository) MemoriesOnlyFrom(ctx context.Context, conversationID string, from time.Time, fromID string, memoryIDs []string) (map[string]bool, error) {
	var ids []string
	if err := r.db.WithContext(ctx).Raw(
		`SELECT ms.memory_id
		 FROM memory_sources ms
		 LEFT JOIN messages m ON m.id = ms.message_id
		  AND m.conversation_id = ? AND (m.created_at, m.id) >= (?, ?::uuid)
		 WHERE ms.memory_id IN ?
		 GROUP BY ms.memory_id
		 HAVING count(*) = count(m.id)`,
		conversationID, from, fromID, memoryIDs,
	).Scan(&ids).Error; err != nil {
		return nil, fmt.Errorf("list memories of replaced messages: %w", err)
	}
	found := make(map[string]bool, len(ids))
	for _, id := range ids {
		found[id] = true
	}
	return found, nil
}

// MessagesExist reports whether every id is still stored.
func (r *Repository) MessagesExist(ctx context.Context, ids []string) (bool, error) {
	var count int
	if err := r.db.WithContext(ctx).Raw(
		`SELECT count(*) FROM messages WHERE id IN ?`, ids,
	).Row().Scan(&count); err != nil {
		return false, fmt.Errorf("check messages: %w", err)
	}
	return count == len(ids), nil
}

// UpdateConversationTimestamp updates the conversation activity time.
func (r *Repository) UpdateConversationTimestamp(tx *gorm.DB, conversationID string, now time.Time) error {
	return tx.Exec(
		`UPDATE conversations SET updated_at = ? WHERE id = ? AND deleted_at IS NULL`,
		now, conversationID,
	).Error
}

// ProfilePreferences returns the user's language, communication style, and
// timezone.
func (r *Repository) ProfilePreferences(ctx context.Context, userID string) (string, string, string, error) {
	var language, style, timezone string
	err := r.db.WithContext(ctx).Raw(
		`SELECT language, communication_style, timezone FROM profiles WHERE user_id = ?`, userID,
	).Row().Scan(&language, &style, &timezone)
	if errors.Is(err, sql.ErrNoRows) {
		return "id", "adaptive", "Asia/Jakarta", nil
	}
	if err != nil {
		return "", "", "", fmt.Errorf("load profile preferences: %w", err)
	}
	return language, style, timezone, nil
}

// ClaimIdempotency inserts the key when unused.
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

// IdempotencyRecord loads a stored key.
func (r *Repository) IdempotencyRecord(tx *gorm.DB, userID, endpoint, key string) (*IdempotencyRecord, error) {
	var record IdempotencyRecord
	if err := tx.Where("user_id = ? AND endpoint = ? AND key = ?", userID, endpoint, key).
		Take(&record).Error; err != nil {
		return nil, err
	}
	return &record, nil
}

// DeleteIdempotencyTx deletes a key inside a transaction.
func (r *Repository) DeleteIdempotencyTx(tx *gorm.DB, id string) error {
	return tx.Exec(`DELETE FROM idempotency_keys WHERE id = ?`, id).Error
}

// AbandonSend removes what a send that produced no reply left behind: its
// idempotency key and, when messageID is set, the user's message. A send whose
// reply was stored keeps both.
func (r *Repository) AbandonSend(ctx context.Context, recordID, messageID string) error {
	return r.Transaction(ctx, func(tx *gorm.DB) error {
		released := tx.Exec(`DELETE FROM idempotency_keys WHERE id = ? AND response_status IS NULL`, recordID)
		if released.Error != nil || released.RowsAffected == 0 || messageID == "" {
			return released.Error
		}
		return tx.Exec(`DELETE FROM messages WHERE id = ?`, messageID).Error
	})
}

// CompleteIdempotency stores the replayable response.
func (r *Repository) CompleteIdempotency(tx *gorm.DB, id string, status int, body []byte) error {
	return tx.Exec(
		`UPDATE idempotency_keys SET response_status = ?, response_body = ?::jsonb WHERE id = ?`,
		status, string(body), id,
	).Error
}

// GetAssistantMessage returns one owned assistant message in a non-deleted
// conversation for feedback. User messages are intentionally excluded.
func (r *Repository) GetAssistantMessage(ctx context.Context, userID, messageID string) (*Message, error) {
	var message Message
	if err := r.db.WithContext(ctx).Raw(
		`SELECT m.id, m.conversation_id, m.user_id, m.role, m.content, m.metadata, m.created_at
		 FROM messages m
		 JOIN conversations c ON c.id = m.conversation_id
		 WHERE m.id = ? AND m.user_id = ? AND m.role = ?
		   AND c.deleted_at IS NULL`,
		messageID, userID, RoleAssistant,
	).Scan(&message).Error; err != nil {
		return nil, err
	}
	if message.ID == "" {
		return nil, gorm.ErrRecordNotFound
	}
	return &message, nil
}

// AddMessageFeedback appends a feedback record.
func (r *Repository) AddMessageFeedback(ctx context.Context, feedback *MessageFeedback) error {
	return r.db.WithContext(ctx).Exec(
		`INSERT INTO message_feedback (id, message_id, user_id, helpful, source_correct, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		feedback.ID, feedback.MessageID, feedback.UserID,
		feedback.Helpful, feedback.SourceCorrect, feedback.CreatedAt,
	).Error
}

// LatestSummary returns the newest rolling summary, or nil when none exists.
func (r *Repository) LatestSummary(ctx context.Context, conversationID string) (*ConversationSummary, error) {
	var summary ConversationSummary
	if err := r.db.WithContext(ctx).Raw(
		`SELECT id, conversation_id, user_id, summary, through_message_id,
		        through_created_at, message_count, prompt_version, model, created_at
		 FROM conversation_summaries
		 WHERE conversation_id = ?
		 ORDER BY created_at DESC, id DESC
		 LIMIT 1`,
		conversationID,
	).Scan(&summary).Error; err != nil {
		return nil, fmt.Errorf("load latest conversation summary: %w", err)
	}
	if summary.ID == "" {
		return nil, nil
	}
	return &summary, nil
}

// MessagesAfter returns messages after a summary boundary in chronological
// order. An empty boundary starts from the beginning.
func (r *Repository) MessagesAfter(ctx context.Context, conversationID string, after time.Time, afterID string, limit int) ([]Message, error) {
	query := `SELECT id, conversation_id, user_id, role, content, created_at
	          FROM messages
	          WHERE conversation_id = ?`
	args := []any{conversationID}
	if !after.IsZero() || afterID != "" {
		query += ` AND (created_at, id) > (?, ?::uuid)`
		args = append(args, after, afterID)
	}
	query += ` ORDER BY created_at ASC, id ASC LIMIT ?`
	args = append(args, limit)

	var messages []Message
	if err := r.db.WithContext(ctx).Raw(query, args...).Scan(&messages).Error; err != nil {
		return nil, fmt.Errorf("load messages for summary: %w", err)
	}
	return messages, nil
}

// InsertSummary stores one rolling summary version.
func (r *Repository) InsertSummary(ctx context.Context, summary *ConversationSummary) error {
	return r.db.WithContext(ctx).Exec(
		`INSERT INTO conversation_summaries
		 (id, conversation_id, user_id, summary, through_message_id,
		  through_created_at, message_count, prompt_version, model, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		summary.ID,
		summary.ConversationID,
		summary.UserID,
		summary.Summary,
		summary.ThroughMessageID,
		summary.ThroughCreatedAt,
		summary.MessageCount,
		summary.PromptVersion,
		summary.Model,
		summary.CreatedAt,
	).Error
}

// MessageCount returns the number of messages in a conversation.
func (r *Repository) MessageCount(ctx context.Context, conversationID string) (int, error) {
	var count int
	if err := r.db.WithContext(ctx).Raw(
		`SELECT count(*) FROM messages WHERE conversation_id = ?`,
		conversationID,
	).Scan(&count).Error; err != nil {
		return 0, fmt.Errorf("count conversation messages: %w", err)
	}
	return count, nil
}

// MessageForEmbedding returns one message in a non-deleted conversation.
func (r *Repository) MessageForEmbedding(ctx context.Context, messageID string) (*Message, error) {
	var message Message
	if err := r.db.WithContext(ctx).Raw(
		`SELECT m.id, m.conversation_id, m.user_id, m.role, m.content, m.created_at
		 FROM messages m
		 JOIN conversations c ON c.id = m.conversation_id
		 WHERE m.id = ? AND c.deleted_at IS NULL`,
		messageID,
	).Scan(&message).Error; err != nil {
		return nil, fmt.Errorf("load message for embedding: %w", err)
	}
	if message.ID == "" {
		return nil, gorm.ErrRecordNotFound
	}
	return &message, nil
}

// MessageBackfillTarget is one message eligible for embedding backfill.
type MessageBackfillTarget struct {
	ID             string `gorm:"column:id"`
	UserID         string `gorm:"column:user_id"`
	ConversationID string `gorm:"column:conversation_id"`
	Content        string `gorm:"column:content"`
}

// MessageBackfillTargets lists messages in non-deleted conversations for
// embedding backfill.
func (r *Repository) MessageBackfillTargets(ctx context.Context, afterID string, limit int) ([]MessageBackfillTarget, error) {
	query := `SELECT m.id, m.user_id, m.conversation_id, m.content
	          FROM messages m
	          JOIN conversations c ON c.id = m.conversation_id
	          WHERE c.deleted_at IS NULL`
	args := []any{}
	if afterID != "" {
		query += ` AND m.id > ?::uuid`
		args = append(args, afterID)
	}
	query += ` ORDER BY m.id LIMIT ?`
	args = append(args, limit)

	var targets []MessageBackfillTarget
	if err := r.db.WithContext(ctx).Raw(query, args...).Scan(&targets).Error; err != nil {
		return nil, fmt.Errorf("list message backfill targets: %w", err)
	}
	return targets, nil
}

// UpsertMessageEmbedding stores one message vector keyed by model.
func (r *Repository) UpsertMessageEmbedding(
	ctx context.Context,
	message *Message,
	model, contentHash, vector string,
) error {
	id, err := ids.New()
	if err != nil {
		return err
	}
	if err := r.db.WithContext(ctx).Exec(
		`INSERT INTO message_embeddings
		 (id, user_id, conversation_id, message_id, embedding_model,
		  content_hash, embedding, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?::vector, now())
		 ON CONFLICT (message_id, embedding_model) DO UPDATE
		 SET embedding = EXCLUDED.embedding,
		     content_hash = EXCLUDED.content_hash,
		     created_at = EXCLUDED.created_at
		 WHERE message_embeddings.content_hash IS DISTINCT FROM EXCLUDED.content_hash`,
		id,
		message.UserID,
		message.ConversationID,
		message.ID,
		model,
		contentHash,
		vector,
	).Error; err != nil {
		return fmt.Errorf("upsert message embedding: %w", err)
	}
	return nil
}

// RecallMessages returns older messages in one conversation ranked by vector
// similarity. Recent messages are excluded by the before boundary. Only
// messages with a current content hash and the configured model are eligible.
func (r *Repository) RecallMessages(
	ctx context.Context,
	userID, conversationID, vector, model string,
	before time.Time,
	beforeID string,
	limit int,
) ([]Message, error) {
	var messages []Message
	if err := r.db.WithContext(ctx).Raw(
		`WITH q AS (SELECT ?::vector AS v)
		 SELECT m.id, m.conversation_id, m.user_id, m.role, m.content, m.created_at
		 FROM messages m
		 JOIN message_embeddings me
		   ON me.message_id = m.id
		  AND me.embedding_model = ?
		  AND me.content_hash = md5(m.content)
		 CROSS JOIN q
		 WHERE m.user_id = ?
		   AND m.conversation_id = ?
		   AND m.role IN ('user', 'assistant')
		   AND (m.created_at, m.id) < (?, ?::uuid)
		   AND 1 - (me.embedding <=> q.v) >= 0.25
		 ORDER BY me.embedding <=> q.v
		 LIMIT ?`,
		vector,
		model,
		userID,
		conversationID,
		before,
		beforeID,
		limit,
	).Scan(&messages).Error; err != nil {
		return nil, fmt.Errorf("recall conversation messages: %w", err)
	}
	return messages, nil
}

// NewID is a small helper used by the service.
func NewID() (string, error) {
	return ids.New()
}

func nullableJSON(data []byte) any {
	if len(data) == 0 {
		return nil
	}
	return string(data)
}

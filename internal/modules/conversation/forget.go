package conversation

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"github.com/ridwanafazn/sela-server/internal/modules/memory"
)

// messageBoundary is the position of one message in its conversation.
type messageBoundary struct {
	ID        string    `gorm:"column:id"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

// forgetMessagesTx deletes messages of one conversation together with what was
// derived from them: rolling summaries, stored replies, memories and insight
// evidence. Embeddings and feedback cascade.
func forgetMessagesTx(ctx context.Context, tx *gorm.DB, userID, conversationID string, messageIDs []string, now time.Time) error {
	if len(messageIDs) == 0 {
		return nil
	}

	// Read before deleting: the links to these memories cascade away.
	var memoryIDs []string
	if err := tx.Raw(
		`SELECT DISTINCT memory_id FROM memory_sources WHERE message_id IN ?`, messageIDs,
	).Scan(&memoryIDs).Error; err != nil {
		return err
	}

	if err := tx.Exec(
		`UPDATE insight_evidence
		 SET message_id = NULL, note = '', source_deleted_at = COALESCE(source_deleted_at, ?)
		 WHERE message_id IN ?`,
		now, messageIDs,
	).Error; err != nil {
		return err
	}
	// Each summary is built on the one before it, so every one from the first
	// deleted message on repeats it.
	if err := tx.Exec(
		`DELETE FROM conversation_summaries
		 WHERE conversation_id = ?
		   AND through_created_at >= (SELECT min(created_at) FROM messages WHERE id IN ?)`,
		conversationID, messageIDs,
	).Error; err != nil {
		return err
	}
	// A stored reply holds both texts and would be replayed to the same key.
	if err := tx.Exec(
		`DELETE FROM idempotency_keys
		 WHERE user_id = ? AND endpoint = ?
		   AND key IN (SELECT idempotency_key::text FROM messages
		               WHERE id IN ? AND idempotency_key IS NOT NULL)`,
		userID, sendEndpoint(conversationID), messageIDs,
	).Error; err != nil {
		return err
	}
	if err := tx.Exec(
		`DELETE FROM messages WHERE conversation_id = ? AND id IN ?`, conversationID, messageIDs,
	).Error; err != nil {
		return err
	}
	return memory.ReconcileForgottenTx(ctx, tx, userID, memoryIDs, now)
}

func sendEndpoint(conversationID string) string {
	return "POST /conversations/" + conversationID + "/messages"
}

// DeleteMessage removes one exchange: the person's message and the reply to it,
// whichever of the two was chosen. A reply without its question, or two
// questions in a row, would mislead both the reader and the model.
func (s *Service) DeleteMessage(ctx context.Context, userID, messageID string) error {
	now := s.now().UTC()
	err := s.repo.Transaction(ctx, func(tx *gorm.DB) error {
		var target Message
		// The conversation stays locked so a reply cannot land between choosing
		// the messages and deleting them.
		if err := tx.Raw(
			`SELECT m.id, m.conversation_id, m.role, m.created_at
			 FROM messages m
			 JOIN conversations c ON c.id = m.conversation_id
			 WHERE m.id = ? AND m.user_id = ? AND c.deleted_at IS NULL
			 FOR UPDATE OF c`,
			messageID, userID,
		).Scan(&target).Error; err != nil {
			return err
		}
		if target.ID == "" {
			return gorm.ErrRecordNotFound
		}
		ids, err := exchangeMessageIDs(tx, &target)
		if err != nil {
			return err
		}
		return forgetMessagesTx(ctx, tx, userID, target.ConversationID, ids, now)
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return messageNotFound()
	}
	return err
}

// exchangeMessageIDs lists the person's message at or before target and the
// replies up to their next one.
func exchangeMessageIDs(tx *gorm.DB, target *Message) ([]string, error) {
	var start messageBoundary
	if err := tx.Raw(
		`SELECT id, created_at FROM messages
		 WHERE conversation_id = ? AND role = ? AND (created_at, id) <= (?, ?::uuid)
		 ORDER BY created_at DESC, id DESC LIMIT 1`,
		target.ConversationID, RoleUser, target.CreatedAt, target.ID,
	).Scan(&start).Error; err != nil {
		return nil, err
	}
	if start.ID == "" {
		return []string{target.ID}, nil
	}
	var ids []string
	if err := tx.Raw(
		`SELECT m.id FROM messages m
		 WHERE m.conversation_id = ? AND (m.created_at, m.id) >= (?, ?::uuid)
		   AND NOT EXISTS (
		     SELECT 1 FROM messages n
		     WHERE n.conversation_id = m.conversation_id AND n.role = ?
		       AND (n.created_at, n.id) > (?, ?::uuid)
		       AND (n.created_at, n.id) <= (m.created_at, m.id)
		   )`,
		target.ConversationID, start.CreatedAt, start.ID,
		RoleUser, start.CreatedAt, start.ID,
	).Scan(&ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

// replacedFrom locates the person's message that a send takes the place of.
func replacedFrom(tx *gorm.DB, userID, conversationID, messageID string) (*messageBoundary, error) {
	var boundary messageBoundary
	if err := tx.Raw(
		`SELECT id, created_at FROM messages
		 WHERE id = ? AND conversation_id = ? AND user_id = ? AND role = ?`,
		messageID, conversationID, userID, RoleUser,
	).Scan(&boundary).Error; err != nil {
		return nil, err
	}
	if boundary.ID == "" {
		return nil, messageNotFound()
	}
	return &boundary, nil
}

// settleSendTx runs just before a reply is stored. It refuses when the person
// deleted their message in the meantime, and drops what the new message
// replaces, so nothing is lost when no reply ever comes.
func (s *Service) settleSendTx(ctx context.Context, tx *gorm.DB, sent *Message, replaced *messageBoundary) error {
	// Same lock as DeleteMessage, taken first by both.
	if err := tx.Exec(`SELECT id FROM conversations WHERE id = ? FOR UPDATE`, sent.ConversationID).Error; err != nil {
		return err
	}
	var held string
	if err := tx.Raw(`SELECT id FROM messages WHERE id = ? FOR UPDATE`, sent.ID).Scan(&held).Error; err != nil {
		return err
	}
	if held == "" {
		return errSendWithdrawn()
	}
	if replaced == nil {
		return nil
	}
	var ids []string
	if err := tx.Raw(
		`SELECT id FROM messages
		 WHERE conversation_id = ? AND (created_at, id) >= (?, ?::uuid) AND id <> ?`,
		sent.ConversationID, replaced.CreatedAt, replaced.ID, sent.ID,
	).Scan(&ids).Error; err != nil {
		return err
	}
	return forgetMessagesTx(ctx, tx, sent.UserID, sent.ConversationID, ids, s.now().UTC())
}

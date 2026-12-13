package memory

import (
	"context"
	"time"

	"gorm.io/gorm"
)

// ReconcileForgottenTx settles the memories that were drawn from deleted
// messages. It runs after the messages are gone, so the caller passes the ids it
// read before deleting. A memory with nothing left behind it is removed, unless
// the person confirmed it: that one goes back to candidate for them to review.
func ReconcileForgottenTx(ctx context.Context, tx *gorm.DB, userID string, memoryIDs []string, now time.Time) error {
	if len(memoryIDs) == 0 {
		return nil
	}
	db := tx.WithContext(ctx)
	if err := db.Exec(
		`UPDATE personal_memories m
		 SET source_count = `+eligibleSourceCountSQL+`,
		     status = CASE
		       WHEN `+eligibleSourceCountSQL+` > 0 THEN m.status
		       WHEN m.last_confirmed_at IS NULL THEN 'deleted'
		       WHEN m.status = 'active' THEN 'candidate'
		       ELSE m.status
		     END,
		     deleted_at = CASE
		       WHEN `+eligibleSourceCountSQL+` = 0 AND m.last_confirmed_at IS NULL THEN ?
		       ELSE m.deleted_at
		     END,
		     updated_at = ?
		 WHERE m.user_id = ? AND m.deleted_at IS NULL AND m.id IN ?`,
		now, now, userID, memoryIDs,
	).Error; err != nil {
		return err
	}
	return db.Exec(
		`UPDATE insight_evidence e
		 SET source_deleted_at = ?
		 FROM personal_memories m
		 WHERE e.memory_id = m.id AND m.user_id = ? AND m.id IN ?
		   AND m.status = 'deleted' AND e.source_deleted_at IS NULL`,
		now, userID, memoryIDs,
	).Error
}

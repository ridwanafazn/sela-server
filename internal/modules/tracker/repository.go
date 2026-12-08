package tracker

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// Repository persists trackers and their events.
type Repository struct {
	db *gorm.DB
}

// NewRepository creates the tracker repository.
func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

const trackerColumns = `id, user_id, kind, name, goal, show_days, started_at, archived_at, created_at, updated_at`

// Count returns how many trackers the user has, archived ones included.
func (r *Repository) Count(ctx context.Context, userID string) (int, error) {
	var count int
	if err := r.db.WithContext(ctx).Raw(
		`SELECT count(*) FROM trackers WHERE user_id = ?`, userID,
	).Scan(&count).Error; err != nil {
		return 0, fmt.Errorf("count trackers: %w", err)
	}
	return count, nil
}

// Create stores a tracker. It reports false when the id already exists.
func (r *Repository) Create(ctx context.Context, t *Tracker) (bool, error) {
	result := r.db.WithContext(ctx).Exec(
		`INSERT INTO trackers (id, user_id, kind, name, goal, show_days, started_at, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (id) DO NOTHING`,
		t.ID, t.UserID, t.Kind, t.Name, t.Goal, t.ShowDays, t.StartedAt, t.CreatedAt, t.UpdatedAt,
	)
	if result.Error != nil {
		return false, fmt.Errorf("create tracker: %w", result.Error)
	}
	return result.RowsAffected == 1, nil
}

// Get returns one tracker owned by the user.
func (r *Repository) Get(ctx context.Context, userID, id string) (*Tracker, error) {
	var t Tracker
	result := r.db.WithContext(ctx).Raw(
		`SELECT `+trackerColumns+` FROM trackers WHERE id = ? AND user_id = ?`, id, userID,
	).Scan(&t)
	if result.Error != nil {
		return nil, fmt.Errorf("load tracker: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return &t, nil
}

// List returns the user's trackers, oldest first.
func (r *Repository) List(ctx context.Context, userID string, includeArchived bool) ([]Tracker, error) {
	query := `SELECT ` + trackerColumns + ` FROM trackers WHERE user_id = ?`
	if !includeArchived {
		query += ` AND archived_at IS NULL`
	}
	query += ` ORDER BY created_at, id`
	var trackers []Tracker
	if err := r.db.WithContext(ctx).Raw(query, userID).Scan(&trackers).Error; err != nil {
		return nil, fmt.Errorf("list trackers: %w", err)
	}
	return trackers, nil
}

// Save writes the editable fields of a tracker.
func (r *Repository) Save(ctx context.Context, t *Tracker) error {
	result := r.db.WithContext(ctx).Exec(
		`UPDATE trackers
		 SET name = ?, goal = ?, show_days = ?, started_at = ?, archived_at = ?, updated_at = ?
		 WHERE id = ? AND user_id = ?`,
		t.Name, t.Goal, t.ShowDays, t.StartedAt, t.ArchivedAt, t.UpdatedAt, t.ID, t.UserID,
	)
	if result.Error != nil {
		return fmt.Errorf("update tracker: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// Delete removes a tracker and, by cascade, its events.
func (r *Repository) Delete(ctx context.Context, userID, id string) error {
	result := r.db.WithContext(ctx).Exec(
		`DELETE FROM trackers WHERE id = ? AND user_id = ?`, id, userID,
	)
	if result.Error != nil {
		return fmt.Errorf("delete tracker: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// EarliestEvent returns the time of the tracker's oldest event, or nil.
func (r *Repository) EarliestEvent(ctx context.Context, trackerID string) (*time.Time, error) {
	var earliest *time.Time
	if err := r.db.WithContext(ctx).Raw(
		`SELECT min(occurred_at) FROM tracker_events WHERE tracker_id = ?`, trackerID,
	).Scan(&earliest).Error; err != nil {
		return nil, fmt.Errorf("find earliest event: %w", err)
	}
	return earliest, nil
}

type boundaryRow struct {
	TrackerID  string
	OccurredAt time.Time
}

// Boundaries returns the time of every slip and start per tracker, oldest
// first.
func (r *Repository) Boundaries(ctx context.Context, userID string, trackerIDs []string) (map[string][]time.Time, error) {
	out := map[string][]time.Time{}
	if len(trackerIDs) == 0 {
		return out, nil
	}
	var rows []boundaryRow
	if err := r.db.WithContext(ctx).Raw(
		`SELECT tracker_id, occurred_at FROM tracker_events
		 WHERE user_id = ? AND tracker_id IN ? AND kind IN ('slip', 'start')
		 ORDER BY occurred_at, id`,
		userID, trackerIDs,
	).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list run boundaries: %w", err)
	}
	for _, row := range rows {
		out[row.TrackerID] = append(out[row.TrackerID], row.OccurredAt)
	}
	return out, nil
}

// Counts returns the event totals per tracker.
func (r *Repository) Counts(ctx context.Context, userID string, trackerIDs []string, now time.Time) (map[string]counts, error) {
	out := map[string]counts{}
	if len(trackerIDs) == 0 {
		return out, nil
	}
	var rows []counts
	if err := r.db.WithContext(ctx).Raw(
		`SELECT tracker_id,
		        count(*) FILTER (WHERE kind = 'slip') AS slip_count,
		        count(*) FILTER (WHERE kind = 'slip' AND occurred_at >= ?) AS slips60d,
		        count(*) FILTER (WHERE kind = 'urge' AND occurred_at >= ?) AS urges30d,
		        max(occurred_at) FILTER (WHERE kind = 'slip') AS last_slip
		 FROM tracker_events
		 WHERE user_id = ? AND tracker_id IN ?
		 GROUP BY tracker_id`,
		now.Add(-60*day), now.Add(-30*day), userID, trackerIDs,
	).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("count tracker events: %w", err)
	}
	for _, row := range rows {
		out[row.TrackerID] = row
	}
	return out, nil
}

// CreateEvent stores an event. It reports false when the id already exists.
func (r *Repository) CreateEvent(ctx context.Context, e *Event, userID string) (bool, error) {
	result := r.db.WithContext(ctx).Exec(
		`INSERT INTO tracker_events (id, tracker_id, user_id, kind, occurred_at, note, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (id) DO NOTHING`,
		e.ID, e.TrackerID, userID, e.Kind, e.OccurredAt, e.Note, e.CreatedAt,
	)
	if result.Error != nil {
		return false, fmt.Errorf("create tracker event: %w", result.Error)
	}
	return result.RowsAffected == 1, nil
}

// Event returns one event of a tracker owned by the user.
func (r *Repository) Event(ctx context.Context, userID, trackerID, eventID string) (*Event, error) {
	var event Event
	result := r.db.WithContext(ctx).Raw(
		`SELECT id, tracker_id, kind, occurred_at, note, created_at
		 FROM tracker_events WHERE id = ? AND tracker_id = ? AND user_id = ?`,
		eventID, trackerID, userID,
	).Scan(&event)
	if result.Error != nil {
		return nil, fmt.Errorf("load tracker event: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return &event, nil
}

// Events returns up to limit events, newest first, older than the cursor.
func (r *Repository) Events(ctx context.Context, trackerID string, beforeTime *time.Time, beforeID string, limit int) ([]Event, error) {
	query := `SELECT id, tracker_id, kind, occurred_at, note, created_at
		FROM tracker_events WHERE tracker_id = ?`
	args := []any{trackerID}
	if beforeTime != nil {
		query += ` AND (occurred_at, id) < (?, ?::uuid)`
		args = append(args, *beforeTime, beforeID)
	}
	query += ` ORDER BY occurred_at DESC, id DESC LIMIT ?`
	args = append(args, limit)

	var events []Event
	if err := r.db.WithContext(ctx).Raw(query, args...).Scan(&events).Error; err != nil {
		return nil, fmt.Errorf("list tracker events: %w", err)
	}
	return events, nil
}

// DeleteEvent removes one event.
func (r *Repository) DeleteEvent(ctx context.Context, userID, trackerID, eventID string) error {
	result := r.db.WithContext(ctx).Exec(
		`DELETE FROM tracker_events WHERE id = ? AND tracker_id = ? AND user_id = ?`,
		eventID, trackerID, userID,
	)
	if result.Error != nil {
		return fmt.Errorf("delete tracker event: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

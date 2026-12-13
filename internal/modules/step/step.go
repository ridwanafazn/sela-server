// Package step keeps the small things a person chose to try, and asks about
// them again after a few days. There are no counts, scores, or streaks.
package step

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/ridwanafazn/sela-server/internal/shared/apierrors"
	"github.com/ridwanafazn/sela-server/internal/shared/ids"
)

// Step statuses.
const (
	StatusOpen    = "open"
	StatusDone    = "done"
	StatusDropped = "dropped"
)

const (
	// askAfter is how long a step rests before the person is asked about it.
	askAfter     = 3 * 24 * time.Hour
	maxTextRunes = 200
	maxNoteRunes = 500
	maxOpen      = 20
	listLimit    = 50
)

// Step is the persistence model.
type Step struct {
	ID        string    `gorm:"column:id"`
	UserID    string    `gorm:"column:user_id"`
	InsightID *string   `gorm:"column:insight_id"`
	Text      string    `gorm:"column:text"`
	Status    string    `gorm:"column:status"`
	Note      *string   `gorm:"column:note"`
	CheckInAt time.Time `gorm:"column:check_in_at"`
	CreatedAt time.Time `gorm:"column:created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at"`
}

// View is the API representation of a step.
type View struct {
	ID        string    `json:"id"`
	InsightID *string   `json:"insight_id"`
	Text      string    `json:"text"`
	Status    string    `json:"status"`
	Note      *string   `json:"note"`
	CheckInAt time.Time `json:"check_in_at"`
	// Due means it is time to ask how it went.
	Due       bool      `json:"due"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Update is what a person can change about a step.
type Update struct {
	Status *string
	Note   *string
	// Later asks again after another rest.
	Later bool
}

// Service manages one person's steps.
type Service struct {
	db  *gorm.DB
	now func() time.Time
}

// NewService creates the step service.
func NewService(db *gorm.DB) *Service {
	return &Service{db: db, now: time.Now}
}

const columns = `id, user_id, insight_id, text, status, note, check_in_at, created_at, updated_at`

func (s *Service) view(step Step) View {
	return View{
		ID: step.ID, InsightID: step.InsightID, Text: step.Text, Status: step.Status,
		Note: step.Note, CheckInAt: step.CheckInAt,
		Due:       step.Status == StatusOpen && !step.CheckInAt.After(s.now()),
		CreatedAt: step.CreatedAt, UpdatedAt: step.UpdatedAt,
	}
}

// List returns open steps first, then the newest finished ones.
func (s *Service) List(ctx context.Context, userID string) ([]View, error) {
	var steps []Step
	if err := s.db.WithContext(ctx).Raw(
		`SELECT `+columns+` FROM steps WHERE user_id = ?
		 ORDER BY status <> 'open', created_at DESC, id DESC LIMIT ?`,
		userID, listLimit,
	).Scan(&steps).Error; err != nil {
		return nil, fmt.Errorf("list steps: %w", err)
	}
	views := make([]View, 0, len(steps))
	for _, step := range steps {
		views = append(views, s.view(step))
	}
	return views, nil
}

// Create keeps a step. The same open text is returned instead of being doubled,
// and created reports which of the two happened.
func (s *Service) Create(ctx context.Context, userID, text string, insightID *string) (View, bool, error) {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" || utf8.RuneCountInString(text) > maxTextRunes {
		return View{}, false, invalid("text", "Write 1 to 200 characters.")
	}
	db := s.db.WithContext(ctx)

	if insightID != nil {
		var owned int64
		if err := db.Raw(
			`SELECT count(*) FROM insights WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
			*insightID, userID,
		).Scan(&owned).Error; err != nil {
			return View{}, false, fmt.Errorf("check step insight: %w", err)
		}
		if owned == 0 {
			return View{}, false, invalid("insight_id", "The insight was not found.")
		}
	}

	var existing Step
	if err := db.Raw(
		`SELECT `+columns+` FROM steps WHERE user_id = ? AND status = 'open' AND lower(text) = lower(?)`,
		userID, text,
	).Scan(&existing).Error; err != nil {
		return View{}, false, fmt.Errorf("find step: %w", err)
	}
	if existing.ID != "" {
		return s.view(existing), false, nil
	}

	var open int64
	if err := db.Raw(
		`SELECT count(*) FROM steps WHERE user_id = ? AND status = 'open'`, userID,
	).Scan(&open).Error; err != nil {
		return View{}, false, fmt.Errorf("count steps: %w", err)
	}
	if open >= maxOpen {
		return View{}, false, apierrors.Conflict("There are already 20 open steps. Finish or let go of one first.")
	}

	id, err := ids.New()
	if err != nil {
		return View{}, false, err
	}
	now := s.now().UTC()
	step := Step{
		ID: id, UserID: userID, InsightID: insightID, Text: text, Status: StatusOpen,
		CheckInAt: now.Add(askAfter), CreatedAt: now, UpdatedAt: now,
	}
	if err := db.Exec(
		`INSERT INTO steps (`+columns+`) VALUES (?, ?, ?, ?, ?, NULL, ?, ?, ?)`,
		step.ID, step.UserID, step.InsightID, step.Text, step.Status,
		step.CheckInAt, step.CreatedAt, step.UpdatedAt,
	).Error; err != nil {
		return View{}, false, fmt.Errorf("insert step: %w", err)
	}
	return s.view(step), true, nil
}

// Update changes one owned step.
func (s *Service) Update(ctx context.Context, userID, id string, change Update) (View, error) {
	db := s.db.WithContext(ctx)
	step, err := s.get(db, userID, id)
	if err != nil {
		return View{}, err
	}
	if change.Status != nil {
		switch *change.Status {
		case StatusOpen, StatusDone, StatusDropped:
		default:
			return View{}, invalid("status", "Use open, done, or dropped.")
		}
		step.Status = *change.Status
	}
	if change.Note != nil {
		note := strings.TrimSpace(*change.Note)
		if utf8.RuneCountInString(note) > maxNoteRunes {
			return View{}, invalid("note", "Write at most 500 characters.")
		}
		step.Note = nil
		if note != "" {
			step.Note = &note
		}
	}
	now := s.now().UTC()
	if change.Later {
		step.CheckInAt = now.Add(askAfter)
	}
	step.UpdatedAt = now
	err = db.Exec(
		`UPDATE steps SET status = ?, note = ?, check_in_at = ?, updated_at = ? WHERE id = ? AND user_id = ?`,
		step.Status, step.Note, step.CheckInAt, step.UpdatedAt, id, userID,
	).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) || (err != nil && strings.Contains(err.Error(), "steps_open_text_key")) {
		return View{}, apierrors.Conflict("The same step is already open.")
	}
	if err != nil {
		return View{}, fmt.Errorf("update step: %w", err)
	}
	return s.view(step), nil
}

// Delete removes one owned step for real.
func (s *Service) Delete(ctx context.Context, userID, id string) error {
	result := s.db.WithContext(ctx).Exec(`DELETE FROM steps WHERE id = ? AND user_id = ?`, id, userID)
	if result.Error != nil {
		return fmt.Errorf("delete step: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return notFound()
	}
	return nil
}

func (s *Service) get(db *gorm.DB, userID, id string) (Step, error) {
	var step Step
	if err := db.Raw(
		`SELECT `+columns+` FROM steps WHERE id = ? AND user_id = ?`, id, userID,
	).Scan(&step).Error; err != nil {
		return Step{}, fmt.Errorf("load step: %w", err)
	}
	if step.ID == "" {
		return Step{}, notFound()
	}
	return step, nil
}

func notFound() error {
	return apierrors.NotFound("The step was not found.")
}

func invalid(field, message string) error {
	return apierrors.Validation("The request is invalid.", apierrors.Detail{
		Field: field, Code: "INVALID", Message: message,
	})
}

// Package timeline keeps the moments a person places on their own life line.
package timeline

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/ridwanafazn/sela-server/internal/shared/apierrors"
	"github.com/ridwanafazn/sela-server/internal/shared/ids"
)

const (
	maxTitleRunes = 120
	maxNoteRunes  = 500
	maxStageRunes = 40
	maxMoments    = 300
	firstYear     = 1900
)

// Moment is one point on the life line.
type Moment struct {
	ID    string  `json:"id" gorm:"column:id"`
	Year  int     `json:"year" gorm:"column:year"`
	Title string  `json:"title" gorm:"column:title"`
	Note  *string `json:"note" gorm:"column:note"`
	Stage *string `json:"stage" gorm:"column:stage"`
	// Source says where SELA read a moment it filled in; nil for the person's own.
	Source *string `json:"source" gorm:"column:source"`
	// SourceID names that writing, so the app can open it.
	SourceID  *string   `json:"source_id" gorm:"column:source_id"`
	CreatedAt time.Time `json:"created_at" gorm:"column:created_at"`
	UpdatedAt time.Time `json:"updated_at" gorm:"column:updated_at"`
}

// Input is what a person writes about a moment. A change replaces all of it.
type Input struct {
	Year  int     `json:"year"`
	Title string  `json:"title"`
	Note  *string `json:"note"`
	Stage *string `json:"stage"`
}

// Service manages one person's moments.
type Service struct {
	db  *gorm.DB
	now func() time.Time
}

// NewService creates the timeline service.
func NewService(db *gorm.DB) *Service {
	return &Service{db: db, now: time.Now}
}

const columns = `id, year, title, note, stage, source, source_id, created_at, updated_at`

// List returns every moment, latest year first; within a year, the order they
// were added. A moment SELA filled in goes away with the writing it came from.
func (s *Service) List(ctx context.Context, userID string) ([]Moment, error) {
	moments := []Moment{}
	if err := s.db.WithContext(ctx).Raw(
		`SELECT `+columns+` FROM life_moments l WHERE user_id = ?
		   -- Deleted messages leave no row behind, so the source must still exist.
		   AND (source IS DISTINCT FROM 'journal' OR EXISTS (
		     SELECT 1 FROM journals j WHERE j.id = l.source_id AND j.deleted_at IS NULL))
		   AND (source IS DISTINCT FROM 'memory' OR EXISTS (
		     SELECT 1 FROM personal_memories m WHERE m.id = l.source_id AND m.deleted_at IS NULL))
		   AND (source IS DISTINCT FROM 'message' OR EXISTS (
		     SELECT 1 FROM messages s JOIN conversations c ON c.id = s.conversation_id
		     WHERE s.id = l.source_id AND c.deleted_at IS NULL))
		 ORDER BY year DESC, created_at, id`, userID,
	).Scan(&moments).Error; err != nil {
		return nil, fmt.Errorf("list moments: %w", err)
	}
	return moments, nil
}

// Create adds a moment.
func (s *Service) Create(ctx context.Context, userID string, input Input) (Moment, error) {
	moment, err := s.clean(input)
	if err != nil {
		return Moment{}, err
	}
	db := s.db.WithContext(ctx)
	var count int64
	if err := db.Raw(`SELECT count(*) FROM life_moments WHERE user_id = ?`, userID).Scan(&count).Error; err != nil {
		return Moment{}, fmt.Errorf("count moments: %w", err)
	}
	if count >= maxMoments {
		return Moment{}, apierrors.Conflict("The timeline is full. Remove a moment first.")
	}
	moment.ID, err = ids.New()
	if err != nil {
		return Moment{}, err
	}
	moment.CreatedAt = s.now().UTC()
	moment.UpdatedAt = moment.CreatedAt
	if err := db.Exec(
		`INSERT INTO life_moments (user_id, `+columns+`) VALUES (?, ?, ?, ?, ?, ?, NULL, NULL, ?, ?)`,
		userID, moment.ID, moment.Year, moment.Title, moment.Note, moment.Stage,
		moment.CreatedAt, moment.UpdatedAt,
	).Error; err != nil {
		return Moment{}, fmt.Errorf("insert moment: %w", err)
	}
	return moment, nil
}

// Update replaces one owned moment.
func (s *Service) Update(ctx context.Context, userID, id string, input Input) (Moment, error) {
	moment, err := s.clean(input)
	if err != nil {
		return Moment{}, err
	}
	var updated Moment
	if err := s.db.WithContext(ctx).Raw(
		// Changed by hand, it is the person's own from here on.
		`UPDATE life_moments SET year = ?, title = ?, note = ?, stage = ?, updated_at = ?,
		   source = NULL, source_id = NULL
		 WHERE id = ? AND user_id = ? RETURNING `+columns,
		moment.Year, moment.Title, moment.Note, moment.Stage, s.now().UTC(), id, userID,
	).Scan(&updated).Error; err != nil {
		return Moment{}, fmt.Errorf("update moment: %w", err)
	}
	if updated.ID == "" {
		return Moment{}, notFound()
	}
	return updated, nil
}

// Delete removes one owned moment for real.
func (s *Service) Delete(ctx context.Context, userID, id string) error {
	result := s.db.WithContext(ctx).Exec(`DELETE FROM life_moments WHERE id = ? AND user_id = ?`, id, userID)
	if result.Error != nil {
		return fmt.Errorf("delete moment: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return notFound()
	}
	return nil
}

func (s *Service) clean(input Input) (Moment, error) {
	// A day ahead of UTC is already in the new year somewhere.
	latest := s.now().UTC().Add(24 * time.Hour).Year()
	if input.Year < firstYear || input.Year > latest {
		return Moment{}, invalid("year", "Use a year between 1900 and this year.")
	}
	title := strings.Join(strings.Fields(input.Title), " ")
	if title == "" || utf8.RuneCountInString(title) > maxTitleRunes {
		return Moment{}, invalid("title", "Write 1 to 120 characters.")
	}
	note, err := optional(input.Note, maxNoteRunes, "note")
	if err != nil {
		return Moment{}, err
	}
	stage, err := optional(input.Stage, maxStageRunes, "stage")
	if err != nil {
		return Moment{}, err
	}
	return Moment{Year: input.Year, Title: title, Note: note, Stage: stage}, nil
}

func optional(value *string, limit int, field string) (*string, error) {
	if value == nil {
		return nil, nil
	}
	text := strings.TrimSpace(*value)
	if text == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(text) > limit {
		return nil, invalid(field, fmt.Sprintf("Write at most %d characters.", limit))
	}
	return &text, nil
}

func notFound() error {
	return apierrors.NotFound("The moment was not found.")
}

func invalid(field, message string) error {
	return apierrors.Validation("The request is invalid.", apierrors.Detail{
		Field: field, Code: "INVALID", Message: message,
	})
}

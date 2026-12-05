package theme

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"gorm.io/gorm"

	"github.com/ridwanafazn/sela-server/internal/shared/apierrors"
)

const (
	dateLayout    = "2006-01-02"
	backfillLimit = 30
)

// Enqueuer schedules theme extraction for journals written before the user
// allowed it.
type Enqueuer interface {
	EnqueueJournalThemeBackfill(ctx context.Context, userID, journalID, contentHash, batch string, runAt time.Time) error
}

// Service applies theme rules for the API.
type Service struct {
	repo   *Repository
	queue  Enqueuer
	hasher func(string) string
	log    *slog.Logger
	now    func() time.Time
}

// NewService creates the theme service.
func NewService(repo *Repository, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{repo: repo, log: log, now: time.Now}
}

// WithBackfill enables reading recent journals when extraction is turned on.
func (s *Service) WithBackfill(queue Enqueuer, hasher func(string) string) *Service {
	s.queue = queue
	s.hasher = hasher
	return s
}

// Overview lists themes with the dates they were written about. Sensitive
// themes stay out unless the user allowed sensitive memory, because this list
// is what the home screen shows.
func (s *Service) Overview(ctx context.Context, userID string, from, to *time.Time) (*Overview, error) {
	sensitive, err := s.repo.SensitiveConsent(ctx, userID)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.Marks(ctx, userID, from, to, sensitive)
	if err != nil {
		return nil, err
	}
	count, err := s.repo.JournalCount(ctx, userID, from, to)
	if err != nil {
		return nil, err
	}
	return &Overview{JournalCount: count, Themes: summarize(rows)}, nil
}

// summarize groups newest-first marks into themes, most written first.
func summarize(rows []markRow) []Summary {
	index := map[string]int{}
	themes := []Summary{}
	for _, row := range rows {
		date := row.EntryDate.Format(dateLayout)
		position, found := index[row.ThemeID]
		if !found {
			position = len(themes)
			index[row.ThemeID] = position
			themes = append(themes, Summary{ID: row.ThemeID, Name: row.Name, LastDate: date, Entries: []Mark{}})
		}
		themes[position].EntryCount++
		if len(themes[position].Entries) < maxEntriesPerTheme {
			themes[position].Entries = append(themes[position].Entries, Mark{JournalID: row.JournalID, EntryDate: date})
		}
	}
	sort.SliceStable(themes, func(a, b int) bool {
		if themes[a].EntryCount != themes[b].EntryCount {
			return themes[a].EntryCount > themes[b].EntryCount
		}
		if themes[a].LastDate != themes[b].LastDate {
			return themes[a].LastDate > themes[b].LastDate
		}
		return themes[a].Name < themes[b].Name
	})
	return themes
}

// Get returns one theme with its journals.
func (s *Service) Get(ctx context.Context, userID, themeID string) (*Detail, error) {
	ref, err := s.repo.Theme(ctx, userID, themeID)
	if err != nil {
		return nil, apiError(err)
	}
	entries, err := s.repo.Entries(ctx, userID, themeID)
	if err != nil {
		return nil, err
	}
	return &Detail{ID: ref.ID, Name: ref.Name, Entries: entries}, nil
}

// JournalThemes lists the themes of one journal.
func (s *Service) JournalThemes(ctx context.Context, userID, journalID string) ([]JournalTheme, error) {
	if err := s.requireJournal(ctx, userID, journalID); err != nil {
		return nil, err
	}
	return s.repo.JournalThemes(ctx, journalID)
}

// Attach adds a theme the user named to a journal.
func (s *Service) Attach(ctx context.Context, userID, journalID, raw string) (*JournalTheme, error) {
	name, err := requireName(raw)
	if err != nil {
		return nil, err
	}
	if err := s.requireJournal(ctx, userID, journalID); err != nil {
		return nil, err
	}
	attached, err := s.repo.Attach(ctx, userID, journalID, name, s.now().UTC())
	if err != nil {
		return nil, apiError(err)
	}
	return attached, nil
}

// Detach removes a theme from a journal.
func (s *Service) Detach(ctx context.Context, userID, journalID, themeID string) error {
	if err := s.requireJournal(ctx, userID, journalID); err != nil {
		return err
	}
	return apiError(s.repo.Detach(ctx, journalID, themeID, s.now().UTC()))
}

// Rename changes a theme's name.
func (s *Service) Rename(ctx context.Context, userID, themeID, raw string) (*Ref, error) {
	name, err := requireName(raw)
	if err != nil {
		return nil, err
	}
	ref, err := s.repo.Rename(ctx, userID, themeID, name, s.now().UTC())
	if err != nil {
		return nil, apiError(err)
	}
	return ref, nil
}

// Merge folds one theme into another.
func (s *Service) Merge(ctx context.Context, userID, themeID, intoID string) (*Ref, error) {
	if themeID == intoID {
		return nil, apierrors.Validation("The request is invalid.", apierrors.Detail{
			Field:   "into_theme_id",
			Code:    "INVALID_VALUE",
			Message: "A theme cannot be merged into itself.",
		})
	}
	ref, err := s.repo.Merge(ctx, userID, themeID, intoID, s.now().UTC())
	if err != nil {
		return nil, apiError(err)
	}
	return ref, nil
}

// Delete removes a theme and keeps extraction from bringing it back.
func (s *Service) Delete(ctx context.Context, userID, themeID string) error {
	return apiError(s.repo.Delete(ctx, userID, themeID, s.now().UTC()))
}

// Backfill queues extraction for the newest journals that have no theme. It
// runs only when the user turns extraction on, so the cost is bounded.
func (s *Service) Backfill(ctx context.Context, userID string) error {
	if s.queue == nil || s.hasher == nil {
		return nil
	}
	journals, err := s.repo.Unread(ctx, userID, backfillLimit)
	if err != nil {
		return err
	}
	now := s.now().UTC()
	batch := now.Format(time.RFC3339Nano)
	for _, entry := range journals {
		if err := s.queue.EnqueueJournalThemeBackfill(ctx, userID, entry.ID, s.hasher(entry.Content), batch, now); err != nil {
			return fmt.Errorf("enqueue theme backfill: %w", err)
		}
	}
	return nil
}

func (s *Service) requireJournal(ctx context.Context, userID, journalID string) error {
	owned, err := s.repo.OwnsJournal(ctx, userID, journalID)
	if err != nil {
		return err
	}
	if !owned {
		return apierrors.NotFound("The journal was not found.")
	}
	return nil
}

func requireName(raw string) (string, error) {
	name, ok := CleanName(raw)
	if !ok {
		return "", apierrors.Validation("The request is invalid.", apierrors.Detail{
			Field:   "name",
			Code:    "INVALID_VALUE",
			Message: "A theme name needs 1 to 40 characters on one line.",
		})
	}
	return name, nil
}

func apiError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, gorm.ErrRecordNotFound):
		return apierrors.NotFound("The theme was not found.")
	case errors.Is(err, ErrNameTaken):
		return apierrors.Conflict("Another theme already has this name. Merge them instead.")
	case errors.Is(err, ErrTooMany):
		return apierrors.Validation("The request is invalid.", apierrors.Detail{
			Field:   "name",
			Code:    "TOO_MANY",
			Message: "This journal already has the maximum number of themes.",
		})
	default:
		return err
	}
}

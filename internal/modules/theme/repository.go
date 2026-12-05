package theme

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/ridwanafazn/sela-server/internal/shared/ids"
	"github.com/ridwanafazn/sela-server/internal/shared/prompttext"
)

// ErrNameTaken reports that another visible theme already has the name.
var ErrNameTaken = errors.New("theme name is already used")

// ErrTooMany reports that a journal already carries the maximum themes.
var ErrTooMany = errors.New("journal has too many themes")

// Repository persists themes and their journal links.
type Repository struct {
	db *gorm.DB
}

// NewRepository creates the theme repository.
func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

const visible = `t.deleted_at IS NULL AND t.merged_into_id IS NULL`

type markRow struct {
	ThemeID   string
	Name      string
	JournalID string
	EntryDate time.Time
}

// Marks returns every visible theme link of the user's published journals,
// newest first.
func (r *Repository) Marks(ctx context.Context, userID string, from, to *time.Time, includeSensitive bool) ([]markRow, error) {
	query := `SELECT t.id AS theme_id, t.name, j.id AS journal_id, j.entry_date
		FROM themes t
		JOIN journal_themes jt ON jt.theme_id = t.id AND jt.removed_at IS NULL
		JOIN journals j ON j.id = jt.journal_id AND j.user_id = t.user_id
		     AND j.deleted_at IS NULL AND j.status = 'active'
		WHERE t.user_id = ? AND ` + visible
	args := []any{userID}
	if !includeSensitive {
		query += ` AND NOT t.sensitive`
	}
	if from != nil {
		query += ` AND j.entry_date >= ?`
		args = append(args, *from)
	}
	if to != nil {
		query += ` AND j.entry_date <= ?`
		args = append(args, *to)
	}
	query += ` ORDER BY j.entry_date DESC, j.created_at DESC, t.name`

	var rows []markRow
	if err := r.db.WithContext(ctx).Raw(query, args...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list theme marks: %w", err)
	}
	return rows, nil
}

// JournalCount counts published journals in the range.
func (r *Repository) JournalCount(ctx context.Context, userID string, from, to *time.Time) (int, error) {
	query := `SELECT count(*) FROM journals WHERE user_id = ? AND deleted_at IS NULL AND status = 'active'`
	args := []any{userID}
	if from != nil {
		query += ` AND entry_date >= ?`
		args = append(args, *from)
	}
	if to != nil {
		query += ` AND entry_date <= ?`
		args = append(args, *to)
	}
	var count int
	if err := r.db.WithContext(ctx).Raw(query, args...).Scan(&count).Error; err != nil {
		return 0, fmt.Errorf("count journals: %w", err)
	}
	return count, nil
}

// SensitiveConsent reports whether the user allowed sensitive memory.
func (r *Repository) SensitiveConsent(ctx context.Context, userID string) (bool, error) {
	var granted bool
	if err := r.db.WithContext(ctx).Raw(
		`SELECT COALESCE((SELECT granted FROM memory_consents
		 WHERE user_id = ? AND scope = 'sensitive_memory'), false)`,
		userID,
	).Scan(&granted).Error; err != nil {
		return false, fmt.Errorf("load sensitive consent: %w", err)
	}
	return granted, nil
}

// Theme returns one visible theme owned by the user.
func (r *Repository) Theme(ctx context.Context, userID, themeID string) (*Ref, error) {
	return r.theme(r.db.WithContext(ctx), userID, themeID)
}

func (r *Repository) theme(tx *gorm.DB, userID, themeID string) (*Ref, error) {
	var ref Ref
	result := tx.Raw(
		`SELECT t.id, t.name FROM themes t WHERE t.id = ? AND t.user_id = ? AND `+visible,
		themeID, userID,
	).Scan(&ref)
	if result.Error != nil {
		return nil, fmt.Errorf("load theme: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return &ref, nil
}

// Entries returns the newest published journals that carry the theme, each with
// all of its visible themes.
func (r *Repository) Entries(ctx context.Context, userID, themeID string) ([]Entry, error) {
	var rows []struct {
		JournalID string
		EntryDate time.Time
		Title     *string
		Content   string
	}
	if err := r.db.WithContext(ctx).Raw(
		`SELECT j.id AS journal_id, j.entry_date, j.title, j.content
		 FROM journal_themes jt
		 JOIN journals j ON j.id = jt.journal_id AND j.user_id = ?
		      AND j.deleted_at IS NULL AND j.status = 'active'
		 WHERE jt.theme_id = ? AND jt.removed_at IS NULL
		 ORDER BY j.entry_date DESC, j.created_at DESC
		 LIMIT ?`,
		userID, themeID, maxEntriesPerTheme,
	).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list theme entries: %w", err)
	}

	entries := make([]Entry, 0, len(rows))
	if len(rows) == 0 {
		return entries, nil
	}
	journalIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		journalIDs = append(journalIDs, row.JournalID)
	}

	var links []struct {
		JournalID string
		ID        string
		Name      string
	}
	if err := r.db.WithContext(ctx).Raw(
		`SELECT jt.journal_id, t.id, t.name
		 FROM journal_themes jt JOIN themes t ON t.id = jt.theme_id AND `+visible+`
		 WHERE jt.removed_at IS NULL AND jt.journal_id IN ?
		 ORDER BY t.name`,
		journalIDs,
	).Scan(&links).Error; err != nil {
		return nil, fmt.Errorf("list co-occurring themes: %w", err)
	}
	themes := make(map[string][]Ref, len(rows))
	for _, link := range links {
		themes[link.JournalID] = append(themes[link.JournalID], Ref{ID: link.ID, Name: link.Name})
	}

	for _, row := range rows {
		excerpt := prompttext.TruncateRunes(row.Content, excerptRunes)
		entries = append(entries, Entry{
			JournalID: row.JournalID,
			EntryDate: row.EntryDate.Format(dateLayout),
			Title:     row.Title,
			Excerpt:   excerpt,
			Themes:    themes[row.JournalID],
		})
	}
	return entries, nil
}

// OwnsJournal reports whether the journal exists and belongs to the user.
func (r *Repository) OwnsJournal(ctx context.Context, userID, journalID string) (bool, error) {
	var count int
	if err := r.db.WithContext(ctx).Raw(
		`SELECT count(*) FROM journals WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		journalID, userID,
	).Scan(&count).Error; err != nil {
		return false, fmt.Errorf("check journal ownership: %w", err)
	}
	return count > 0, nil
}

// JournalThemes lists the visible themes of one journal.
func (r *Repository) JournalThemes(ctx context.Context, journalID string) ([]JournalTheme, error) {
	themes := []JournalTheme{}
	if err := r.db.WithContext(ctx).Raw(
		`SELECT t.id, t.name, jt.source
		 FROM journal_themes jt JOIN themes t ON t.id = jt.theme_id AND `+visible+`
		 WHERE jt.journal_id = ? AND jt.removed_at IS NULL
		 ORDER BY jt.created_at, t.name`,
		journalID,
	).Scan(&themes).Error; err != nil {
		return nil, fmt.Errorf("list journal themes: %w", err)
	}
	return themes, nil
}

type storedTheme struct {
	ID           string
	Name         string
	Sensitive    bool
	MergedIntoID *string
	DeletedAt    *time.Time
}

// resolve finds the theme a name stands for, creating it when it is new. A name
// the user deleted yields nil unless revive is set.
func (r *Repository) resolve(tx *gorm.DB, userID, name string, sensitive, revive bool, now time.Time) (*Ref, error) {
	id, err := ids.New()
	if err != nil {
		return nil, err
	}
	normalized := NormalizeName(name)
	if err := tx.Exec(
		`INSERT INTO themes (id, user_id, name, normalized_name, sensitive, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (user_id, normalized_name) DO NOTHING`,
		id, userID, name, normalized, sensitive, now, now,
	).Error; err != nil {
		return nil, fmt.Errorf("create theme: %w", err)
	}

	var stored storedTheme
	if err := tx.Raw(
		`SELECT id, name, sensitive, merged_into_id, deleted_at FROM themes
		 WHERE user_id = ? AND normalized_name = ? FOR UPDATE`,
		userID, normalized,
	).Scan(&stored).Error; err != nil {
		return nil, fmt.Errorf("load theme by name: %w", err)
	}
	if stored.MergedIntoID != nil {
		var target storedTheme
		if err := tx.Raw(
			`SELECT id, name, sensitive, merged_into_id, deleted_at FROM themes
			 WHERE id = ? AND user_id = ? FOR UPDATE`,
			*stored.MergedIntoID, userID,
		).Scan(&target).Error; err != nil {
			return nil, fmt.Errorf("load merged theme: %w", err)
		}
		stored = target
	}
	if stored.DeletedAt != nil {
		if !revive {
			return nil, nil
		}
		if err := tx.Exec(
			`UPDATE themes SET deleted_at = NULL, updated_at = ? WHERE id = ?`,
			now, stored.ID,
		).Error; err != nil {
			return nil, fmt.Errorf("restore theme: %w", err)
		}
	}
	return &Ref{ID: stored.ID, Name: stored.Name}, nil
}

// Attach adds a theme the user named to one journal.
func (r *Repository) Attach(ctx context.Context, userID, journalID, name string, now time.Time) (*JournalTheme, error) {
	var attached *JournalTheme
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ref, err := r.resolve(tx, userID, name, false, true, now)
		if err != nil {
			return err
		}
		if ref == nil {
			return gorm.ErrRecordNotFound
		}
		var others int
		if err := tx.Raw(
			`SELECT count(*) FROM journal_themes
			 WHERE journal_id = ? AND theme_id <> ? AND removed_at IS NULL`,
			journalID, ref.ID,
		).Scan(&others).Error; err != nil {
			return fmt.Errorf("count journal themes: %w", err)
		}
		if others >= maxThemesPerEntry {
			return ErrTooMany
		}
		if err := tx.Exec(
			`INSERT INTO journal_themes (journal_id, theme_id, source, created_at)
			 VALUES (?, ?, ?, ?)
			 ON CONFLICT (journal_id, theme_id)
			 DO UPDATE SET source = EXCLUDED.source, removed_at = NULL`,
			journalID, ref.ID, SourceUser, now,
		).Error; err != nil {
			return fmt.Errorf("attach theme: %w", err)
		}
		attached = &JournalTheme{ID: ref.ID, Name: ref.Name, Source: SourceUser}
		return nil
	})
	return attached, err
}

// Detach removes a theme from one journal and remembers that the user did.
func (r *Repository) Detach(ctx context.Context, journalID, themeID string, now time.Time) error {
	result := r.db.WithContext(ctx).Exec(
		`UPDATE journal_themes SET removed_at = ?
		 WHERE journal_id = ? AND theme_id = ? AND removed_at IS NULL`,
		now, journalID, themeID,
	)
	if result.Error != nil {
		return fmt.Errorf("detach theme: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// Rename changes a theme's name and keeps the old name resolving to it.
func (r *Repository) Rename(ctx context.Context, userID, themeID, name string, now time.Time) (*Ref, error) {
	var renamed *Ref
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		current, err := r.theme(tx, userID, themeID)
		if err != nil {
			return err
		}
		oldKey, newKey := NormalizeName(current.Name), NormalizeName(name)

		if oldKey != newKey {
			var other storedTheme
			result := tx.Raw(
				`SELECT id, merged_into_id, deleted_at FROM themes
				 WHERE user_id = ? AND normalized_name = ?`,
				userID, newKey,
			).Scan(&other)
			if result.Error != nil {
				return fmt.Errorf("check theme name: %w", result.Error)
			}
			if result.RowsAffected > 0 {
				if other.MergedIntoID == nil && other.DeletedAt == nil {
					return ErrNameTaken
				}
				// A hidden row holds the name; it gives way to the user's choice.
				if err := tx.Exec(`DELETE FROM themes WHERE id = ?`, other.ID).Error; err != nil {
					return fmt.Errorf("free theme name: %w", err)
				}
			}
		}

		if err := tx.Exec(
			`UPDATE themes SET name = ?, normalized_name = ?, updated_at = ? WHERE id = ?`,
			name, newKey, now, themeID,
		).Error; err != nil {
			return fmt.Errorf("rename theme: %w", err)
		}

		if oldKey != newKey {
			alias, err := ids.New()
			if err != nil {
				return err
			}
			if err := tx.Exec(
				`INSERT INTO themes (id, user_id, name, normalized_name, merged_into_id, created_at, updated_at)
				 VALUES (?, ?, ?, ?, ?, ?, ?)`,
				alias, userID, current.Name, oldKey, themeID, now, now,
			).Error; err != nil {
				return fmt.Errorf("keep old theme name: %w", err)
			}
		}
		renamed = &Ref{ID: themeID, Name: name}
		return nil
	})
	return renamed, err
}

// Merge moves every link of one theme into another.
func (r *Repository) Merge(ctx context.Context, userID, themeID, intoID string, now time.Time) (*Ref, error) {
	var target *Ref
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := r.theme(tx, userID, themeID); err != nil {
			return err
		}
		into, err := r.theme(tx, userID, intoID)
		if err != nil {
			return err
		}
		statements := []struct {
			query string
			args  []any
		}{
			{
				`INSERT INTO journal_themes (journal_id, theme_id, source, removed_at, created_at)
				 SELECT journal_id, ?, source, removed_at, created_at
				 FROM journal_themes WHERE theme_id = ?
				 ON CONFLICT (journal_id, theme_id) DO UPDATE SET removed_at =
				   CASE WHEN journal_themes.removed_at IS NULL OR EXCLUDED.removed_at IS NULL
				        THEN NULL ELSE journal_themes.removed_at END`,
				[]any{intoID, themeID},
			},
			{`DELETE FROM journal_themes WHERE theme_id = ?`, []any{themeID}},
			{
				`UPDATE themes SET sensitive = sensitive OR
				   (SELECT sensitive FROM themes WHERE id = ?), updated_at = ? WHERE id = ?`,
				[]any{themeID, now, intoID},
			},
			{
				`UPDATE themes SET merged_into_id = ?, updated_at = ?
				 WHERE user_id = ? AND (id = ? OR merged_into_id = ?)`,
				[]any{intoID, now, userID, themeID, themeID},
			},
		}
		for _, statement := range statements {
			if err := tx.Exec(statement.query, statement.args...).Error; err != nil {
				return fmt.Errorf("merge themes: %w", err)
			}
		}
		target = into
		return nil
	})
	return target, err
}

// Delete hides a theme and releases it from every journal.
func (r *Repository) Delete(ctx context.Context, userID, themeID string, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := r.theme(tx, userID, themeID); err != nil {
			return err
		}
		if err := tx.Exec(
			`UPDATE themes SET deleted_at = ?, updated_at = ? WHERE id = ?`,
			now, now, themeID,
		).Error; err != nil {
			return fmt.Errorf("delete theme: %w", err)
		}
		if err := tx.Exec(
			`UPDATE journal_themes SET removed_at = ? WHERE theme_id = ? AND removed_at IS NULL`,
			now, themeID,
		).Error; err != nil {
			return fmt.Errorf("release theme: %w", err)
		}
		return nil
	})
}

// Source is a journal as the extraction worker reads it.
type Source struct {
	ID        string
	UserID    string
	Title     *string
	Content   string
	EntryDate time.Time
	Status    string
	DeletedAt *time.Time
}

// JournalForExtraction loads one journal for the worker.
func (r *Repository) JournalForExtraction(ctx context.Context, journalID string) (*Source, error) {
	var source Source
	result := r.db.WithContext(ctx).Raw(
		`SELECT id, user_id, title, content, entry_date, status, deleted_at
		 FROM journals WHERE id = ?`,
		journalID,
	).Scan(&source)
	if result.Error != nil {
		return nil, fmt.Errorf("load journal for theme extraction: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return &source, nil
}

// Names lists the user's visible theme names, most used first.
func (r *Repository) Names(ctx context.Context, userID string, includeSensitive bool, limit int) ([]string, error) {
	var names []string
	if err := r.db.WithContext(ctx).Raw(
		`SELECT t.name FROM themes t
		 LEFT JOIN journal_themes jt ON jt.theme_id = t.id AND jt.removed_at IS NULL
		 WHERE t.user_id = ? AND `+visible+` AND (? OR NOT t.sensitive)
		 GROUP BY t.id, t.name
		 ORDER BY count(jt.journal_id) DESC, t.name
		 LIMIT ?`,
		userID, includeSensitive, limit,
	).Scan(&names).Error; err != nil {
		return nil, fmt.Errorf("list theme names: %w", err)
	}
	return names, nil
}

// ReplaceAITags makes the journal's suggested themes match the candidates.
// Themes the user added or removed are left as they are.
func (r *Repository) ReplaceAITags(ctx context.Context, userID, journalID string, candidates []Candidate, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		keep := []string{}
		for _, candidate := range candidates {
			ref, err := r.resolve(tx, userID, candidate.Name, candidate.Sensitive, false, now)
			if err != nil {
				return err
			}
			if ref == nil {
				continue
			}
			if candidate.Sensitive {
				if err := tx.Exec(`UPDATE themes SET sensitive = true WHERE id = ?`, ref.ID).Error; err != nil {
					return fmt.Errorf("mark theme sensitive: %w", err)
				}
			}
			if err := tx.Exec(
				`INSERT INTO journal_themes (journal_id, theme_id, source, created_at)
				 VALUES (?, ?, ?, ?)
				 ON CONFLICT (journal_id, theme_id) DO NOTHING`,
				journalID, ref.ID, SourceAI, now,
			).Error; err != nil {
				return fmt.Errorf("attach suggested theme: %w", err)
			}
			keep = append(keep, ref.ID)
		}

		query := `DELETE FROM journal_themes WHERE journal_id = ? AND source = ? AND removed_at IS NULL`
		args := []any{journalID, SourceAI}
		if len(keep) > 0 {
			query += ` AND theme_id NOT IN ?`
			args = append(args, keep)
		}
		if err := tx.Exec(query, args...).Error; err != nil {
			return fmt.Errorf("drop stale suggested themes: %w", err)
		}
		return nil
	})
}

// UnreadJournal is a published journal that has no theme yet.
type UnreadJournal struct {
	ID      string
	Content string
}

// Unread returns the newest published journals without any theme link.
func (r *Repository) Unread(ctx context.Context, userID string, limit int) ([]UnreadJournal, error) {
	var journals []UnreadJournal
	if err := r.db.WithContext(ctx).Raw(
		`SELECT j.id, j.content FROM journals j
		 WHERE j.user_id = ? AND j.deleted_at IS NULL AND j.status = 'active'
		   AND NOT EXISTS (SELECT 1 FROM journal_themes jt WHERE jt.journal_id = j.id)
		 ORDER BY j.entry_date DESC, j.created_at DESC
		 LIMIT ?`,
		userID, limit,
	).Scan(&journals).Error; err != nil {
		return nil, fmt.Errorf("list journals without themes: %w", err)
	}
	return journals, nil
}

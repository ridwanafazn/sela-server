package theme

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/privacy"
	"github.com/ridwanafazn/sela-server/internal/platform/aiusage"
	"github.com/ridwanafazn/sela-server/internal/shared/prompttext"
	"github.com/ridwanafazn/sela-server/prompts"
)

const (
	maxSuggestionsPerEntry = 3
	minSuggestionRunes     = 2
	maxKnownNames          = 40
	extractionMaxTokens    = 1500
	extractionTemperature  = 0.1
	// One backfill job must end well inside the queue's stale lock, or a
	// second worker would take it over.
	backlogBudget       = 8 * time.Minute
	backlogEntryTimeout = time.Minute
	backlogMaxFailures  = 3
)

var extractionSchema = json.RawMessage(`{
  "type": "object",
  "required": ["themes"],
  "properties": {
    "themes": {
      "type": "array",
      "maxItems": 3,
      "items": {
        "type": "object",
        "required": ["name", "sensitive"],
        "properties": {
          "name": {"type": "string", "minLength": 2, "maxLength": 40},
          "sensitive": {"type": "boolean"}
        }
      }
    }
  }
}`)

// Candidate is one theme suggested for a journal.
type Candidate struct {
	Name      string `json:"name"`
	Sensitive bool   `json:"sensitive"`
}

// ExtractionRepository is the persistence the extraction worker needs.
type ExtractionRepository interface {
	JournalForExtraction(ctx context.Context, journalID string) (*Source, error)
	Unread(ctx context.Context, userID string, limit int) ([]UnreadJournal, error)
	SensitiveConsent(ctx context.Context, userID string) (bool, error)
	Names(ctx context.Context, userID string, includeSensitive bool, limit int) ([]string, error)
	ReplaceAITags(ctx context.Context, userID, journalID string, candidates []Candidate, now time.Time) error
}

// PrivacyReader reports what the user allows.
type PrivacyReader interface {
	AIContextMode(ctx context.Context, userID string) (string, error)
	ThemeExtractionEnabled(ctx context.Context, userID string) (bool, error)
}

// ExtractionService suggests themes for published journals.
type ExtractionService struct {
	repo     ExtractionRepository
	llm      ai.LLMProvider
	model    string
	provider string
	usage    *aiusage.Service
	privacy  PrivacyReader
	log      *slog.Logger
	now      func() time.Time
}

// NewExtractionService creates the theme extraction pipeline. A nil privacy
// reader allows nothing.
func NewExtractionService(
	repo ExtractionRepository,
	llm ai.LLMProvider,
	model, provider string,
	usage *aiusage.Service,
	privacyReader PrivacyReader,
	log *slog.Logger,
) *ExtractionService {
	if log == nil {
		log = slog.Default()
	}
	return &ExtractionService{
		repo:     repo,
		llm:      llm,
		model:    model,
		provider: provider,
		usage:    usage,
		privacy:  privacyReader,
		log:      log,
		now:      time.Now,
	}
}

// ProcessJournal suggests themes for one published journal.
func (s *ExtractionService) ProcessJournal(ctx context.Context, journalID string) error {
	entry, err := s.repo.JournalForExtraction(ctx, journalID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if entry.DeletedAt != nil || entry.Status != "active" {
		return nil
	}
	allowed, err := s.allowed(ctx, entry.UserID)
	if err != nil || !allowed {
		return err
	}
	if s.llm == nil {
		return fmt.Errorf("%w: language provider is not configured", ai.ErrInvalidRequest)
	}
	if s.usage != nil {
		exhausted, err := s.usage.Exhausted(ctx, entry.UserID)
		if err != nil {
			s.log.WarnContext(ctx, "theme extraction budget check failed", slog.String("error", err.Error()))
		} else if exhausted {
			s.log.WarnContext(ctx, "theme extraction skipped because the ai budget is exhausted",
				slog.String("journal_id", journalID))
			return nil
		}
	}

	sensitive, err := s.repo.SensitiveConsent(ctx, entry.UserID)
	if err != nil {
		return err
	}
	known, err := s.repo.Names(ctx, entry.UserID, sensitive, maxKnownNames)
	if err != nil {
		return err
	}

	started := time.Now()
	response, err := ai.GenerateWhole(ctx, s.llm, ai.GenerateRequest{
		Model:          s.model,
		System:         prompts.ThemeExtractionV1,
		Messages:       []ai.Message{{Role: ai.RoleUser, Content: extractionInput(entry, known)}},
		Temperature:    extractionTemperature,
		MaxTokens:      extractionMaxTokens,
		ResponseSchema: extractionSchema,
		SessionID:      "theme-extraction:" + entry.ID,
	})
	latency := time.Since(started)
	if err != nil {
		s.record(ctx, entry, s.model, ai.Usage{}, latency, err)
		return err
	}
	parsed, err := parseCandidates(response.Content)
	s.record(ctx, entry, response.Model, response.Usage, latency, err)
	if err != nil {
		return err
	}

	candidates := acceptCandidates(parsed, sensitive)
	if err := s.repo.ReplaceAITags(ctx, entry.UserID, entry.ID, candidates, s.now().UTC()); err != nil {
		return err
	}
	s.log.InfoContext(ctx, "theme extraction completed",
		slog.String("journal_id", journalID),
		slog.String("prompt_version", prompts.ThemeExtractionVersion),
		slog.String("model", response.Model),
		slog.Int("suggested", len(parsed)),
		slog.Int("accepted", len(candidates)),
	)
	return nil
}

// ProcessBacklog reads the user's journals that have no theme, one at a time,
// so each sees the names chosen for the ones before it. Read together they
// would name one subject several ways.
//
// A failure that may pass is returned after the other entries were tried, so
// the job runs again for what is left.
func (s *ExtractionService) ProcessBacklog(ctx context.Context, userID string) error {
	ctx, cancel := context.WithTimeout(ctx, backlogBudget)
	defer cancel()

	journals, err := s.repo.Unread(ctx, userID, backfillLimit)
	if err != nil {
		return err
	}
	var retry error
	failures := 0
	for _, journal := range journals {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("theme backfill ran out of time: %w", err)
		}
		entryCtx, done := context.WithTimeout(ctx, backlogEntryTimeout)
		err := s.ProcessJournal(entryCtx, journal.ID)
		done()
		switch {
		case err == nil:
			failures = 0
		case errors.Is(err, ai.ErrAuthentication):
			return err
		case errors.Is(err, ai.ErrInvalidResponse), errors.Is(err, ai.ErrInvalidRequest):
			s.log.WarnContext(ctx, "theme backfill skipped a journal",
				slog.String("journal_id", journal.ID),
				slog.String("error_category", ai.ErrorCategory(err)))
		default:
			retry = err
			if failures++; failures == backlogMaxFailures {
				return retry
			}
		}
	}
	return retry
}

// allowed fails closed: a lookup error is retried rather than treated as yes.
func (s *ExtractionService) allowed(ctx context.Context, userID string) (bool, error) {
	if s.privacy == nil {
		return false, nil
	}
	enabled, err := s.privacy.ThemeExtractionEnabled(ctx, userID)
	if err != nil {
		return false, fmt.Errorf("load theme extraction preference: %w", err)
	}
	if !enabled {
		return false, nil
	}
	mode, err := s.privacy.AIContextMode(ctx, userID)
	if err != nil {
		return false, fmt.Errorf("load ai context preference: %w", err)
	}
	return mode != privacy.ContextNone, nil
}

func (s *ExtractionService) record(
	ctx context.Context,
	entry *Source,
	model string,
	usage ai.Usage,
	latency time.Duration,
	failure error,
) {
	if s.usage == nil {
		return
	}
	event := aiusage.Event{
		UserID:       entry.UserID,
		Operation:    aiusage.OperationThemeJournal,
		Provider:     s.provider,
		Model:        model,
		InputTokens:  usage.InputTokens,
		OutputTokens: usage.OutputTokens,
		Latency:      latency,
		Success:      failure == nil,
		ReferenceID:  &entry.ID,
	}
	if failure != nil {
		event.ErrorCategory = ai.ErrorCategory(failure)
	}
	s.usage.Record(ctx, event)
}

func extractionInput(entry *Source, known []string) string {
	title := ""
	if entry.Title != nil {
		title = *entry.Title
	}
	var names strings.Builder
	for _, name := range known {
		names.WriteString("- ")
		names.WriteString(prompttext.Escape(name))
		names.WriteByte('\n')
	}
	return fmt.Sprintf(
		"<existing_themes>\n%s</existing_themes>\n<journal date=%q title=%q>\n%s\n</journal>",
		names.String(),
		entry.EntryDate.Format(dateLayout),
		prompttext.Escape(title),
		prompttext.Escape(entry.Content),
	)
}

func parseCandidates(content string) ([]Candidate, error) {
	trimmed := strings.TrimSpace(content)
	trimmed = strings.TrimPrefix(trimmed, "```json")
	trimmed = strings.TrimPrefix(trimmed, "```")
	trimmed = strings.TrimSpace(strings.TrimSuffix(trimmed, "```"))
	if trimmed == "" {
		return nil, fmt.Errorf("%w: empty theme output", ai.ErrInvalidResponse)
	}
	var response struct {
		Themes *[]Candidate `json:"themes"`
	}
	if err := json.Unmarshal([]byte(trimmed), &response); err != nil {
		return nil, fmt.Errorf("%w: decode theme output: %v", ai.ErrInvalidResponse, err)
	}
	// A missing list is a broken answer, not "no themes": dropping every
	// suggestion on it would erase themes the entry already has.
	if response.Themes == nil {
		return nil, fmt.Errorf("%w: theme output has no themes list", ai.ErrInvalidResponse)
	}
	return *response.Themes, nil
}

// acceptCandidates keeps at most three clean, distinct names. Sensitive ones
// are kept only when the user allowed sensitive memory.
func acceptCandidates(parsed []Candidate, sensitiveAllowed bool) []Candidate {
	seen := map[string]bool{}
	accepted := []Candidate{}
	for _, candidate := range parsed {
		if len(accepted) == maxSuggestionsPerEntry {
			break
		}
		if candidate.Sensitive && !sensitiveAllowed {
			continue
		}
		name, ok := CleanName(candidate.Name)
		if !ok || utf8.RuneCountInString(name) < minSuggestionRunes {
			continue
		}
		key := NormalizeName(name)
		if seen[key] {
			continue
		}
		seen[key] = true
		accepted = append(accepted, Candidate{Name: name, Sensitive: candidate.Sensitive})
	}
	return accepted
}

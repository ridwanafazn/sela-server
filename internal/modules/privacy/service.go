package privacy

import (
	"context"
	"log/slog"
	"time"

	"github.com/ridwanafazn/sela-server/internal/shared/apierrors"
)

// Service reads and updates privacy preferences.
type Service struct {
	repo            *Repository
	log             *slog.Logger
	now             func() time.Time
	onThemesAllowed func(ctx context.Context, userID string) error
	consent         ConsentLookup
}

// ConsentLookup reports whether an account confirmed its age and accepted the
// current terms and privacy versions.
type ConsentLookup interface {
	Current(ctx context.Context, userID string) (bool, error)
}

// WithConsent makes background extraction wait for consent. A nil lookup means
// consent is not required.
func (s *Service) WithConsent(lookup ConsentLookup) *Service {
	s.consent = lookup
	return s
}

// consented is true when no consent is required or the account gave it. An
// error fails closed in the callers.
func (s *Service) consented(ctx context.Context, userID string) (bool, error) {
	if s.consent == nil {
		return true, nil
	}
	return s.consent.Current(ctx, userID)
}

// WithThemesAllowed registers work to run when the user turns theme extraction
// on.
func (s *Service) WithThemesAllowed(hook func(ctx context.Context, userID string) error) *Service {
	s.onThemesAllowed = hook
	return s
}

// NewService creates the privacy service.
func NewService(repo *Repository, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{repo: repo, log: log, now: time.Now}
}

// Get returns preferences and relevant consent state.
func (s *Service) Get(ctx context.Context, userID string) (*View, error) {
	preferences, err := s.repo.Get(ctx, userID, s.now().UTC())
	if err != nil {
		return nil, err
	}
	consents, err := s.repo.Consents(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &View{
		AIContextMode:           preferences.AIContextMode,
		MemoryExtractionEnabled: preferences.MemoryExtractionEnabled,
		ThemeExtractionEnabled:  preferences.ThemeExtractionEnabled,
		TrackerContextEnabled:   preferences.TrackerContextEnabled,
		ProfileContextEnabled:   preferences.ProfileContextEnabled,
		SensitiveMemoryGranted:  consents.SensitiveMemoryGranted,
		AdultConfirmed:          consents.AdultConfirmed,
		TermsVersion:            consents.TermsVersion,
		PrivacyVersion:          consents.PrivacyVersion,
		UpdatedAt:               preferences.UpdatedAt,
	}, nil
}

// Update applies a partial update.
func (s *Service) Update(ctx context.Context, userID string, input UpdateInput) (*View, error) {
	if input.AIContextMode != nil {
		switch *input.AIContextMode {
		case ContextNone, ContextJournals, ContextJournalsAndMemories:
		default:
			return nil, apierrors.Validation("The request is invalid.", apierrors.Detail{
				Field:   "ai_context_mode",
				Code:    "INVALID_VALUE",
				Message: "AI context mode must be none, journals, or journals_and_memories.",
			})
		}
	}

	before, err := s.repo.Current(ctx, userID)
	if err != nil {
		return nil, err
	}
	after, err := s.repo.Update(ctx, userID, input.AIContextMode, input.MemoryExtractionEnabled, input.ThemeExtractionEnabled, input.TrackerContextEnabled, input.ProfileContextEnabled, s.now().UTC())
	if err != nil {
		return nil, err
	}
	turnedOn := !before.ThemeExtractionEnabled && after.ThemeExtractionEnabled
	if turnedOn && s.onThemesAllowed != nil {
		// The preference is saved either way; new writing is read from now on.
		if err := s.onThemesAllowed(ctx, userID); err != nil {
			s.log.WarnContext(ctx, "failed to queue earlier journals for themes",
				slog.String("user_id", userID),
				slog.String("error", err.Error()),
			)
		}
	}
	return s.Get(ctx, userID)
}

// AIContextMode returns the effective personal-context policy.
func (s *Service) AIContextMode(ctx context.Context, userID string) (string, error) {
	preferences, err := s.repo.Current(ctx, userID)
	if err != nil {
		return ContextNone, err
	}
	return preferences.AIContextMode, nil
}

// ThemeExtractionEnabled reports whether the user allowed theme extraction.
func (s *Service) ThemeExtractionEnabled(ctx context.Context, userID string) (bool, error) {
	preferences, err := s.repo.Current(ctx, userID)
	if err != nil {
		return false, err
	}
	if !preferences.ThemeExtractionEnabled {
		return false, nil
	}
	return s.consented(ctx, userID)
}

// TrackerContextAllowed reports whether the Companion may read the user's
// trackers. It needs the user's own switch and a context mode that allows
// personal context at all; either one off means no.
func (s *Service) TrackerContextAllowed(ctx context.Context, userID string) (bool, error) {
	preferences, err := s.repo.Current(ctx, userID)
	if err != nil {
		return false, err
	}
	return preferences.TrackerContextEnabled && preferences.AIContextMode != ContextNone, nil
}

// MemoryExtractionEnabled reports whether automatic memory extraction is on.
func (s *Service) MemoryExtractionEnabled(ctx context.Context, userID string) (bool, error) {
	preferences, err := s.repo.Current(ctx, userID)
	if err != nil {
		return false, err
	}
	if !preferences.MemoryExtractionEnabled {
		return false, nil
	}
	return s.consented(ctx, userID)
}

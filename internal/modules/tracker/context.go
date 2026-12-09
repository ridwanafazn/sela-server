package tracker

import (
	"context"
	"fmt"
	"strings"

	"github.com/ridwanafazn/sela-server/internal/shared/prompttext"
)

// ContextGate says whether the Companion may read this user's trackers.
type ContextGate interface {
	TrackerContextAllowed(ctx context.Context, userID string) (bool, error)
}

// WithContextGate sets who decides if trackers may reach the Companion. With no
// gate set, they never do.
func (s *Service) WithContextGate(gate ContextGate) *Service {
	s.gate = gate
	return s
}

// CompanionContext returns the block of tracker facts for the Companion prompt,
// or "" when the user has not allowed it, has no tracker, or a lookup failed.
// It fails closed: a habit someone is trying to stop is sensitive.
func (s *Service) CompanionContext(ctx context.Context, userID string) (string, error) {
	if s.gate == nil {
		return "", nil
	}
	allowed, err := s.gate.TrackerContextAllowed(ctx, userID)
	if err != nil || !allowed {
		return "", err
	}
	views, err := s.List(ctx, userID, false)
	if err != nil {
		return "", err
	}
	return ContextBlock(views), nil
}

// ContextBlock renders tracker facts for the model: kinds, goals, and counts,
// never the user's own notes. A tracker whose count the user hid carries no
// day figure and no date that would give one back, so the Companion cannot
// read out what the app chose not to show. Every word the user wrote (a name)
// is escaped.
func ContextBlock(views []View) string {
	var b strings.Builder
	for _, v := range views {
		b.WriteString("<tracker kind=")
		fmt.Fprintf(&b, "%q goal=%q", v.Kind, v.Goal)
		if v.Name != nil {
			fmt.Fprintf(&b, " name=%q", prompttext.Escape(prompttext.TruncateRunes(*v.Name, maxNameRunes)))
		}
		b.WriteString(">\n")

		s := v.Summary
		if v.ShowDays {
			fmt.Fprintf(&b, "tracking_since: %s\n", v.StartedAt.UTC().Format("2006-01-02"))
			fmt.Fprintf(&b, "days_tracked: %d\n", s.TotalDays)
			if s.CurrentRunDays != nil {
				fmt.Fprintf(&b, "current_run_days: %d\n", *s.CurrentRunDays)
			}
			if s.LongestRunDays != nil {
				fmt.Fprintf(&b, "longest_run_days: %d\n", *s.LongestRunDays)
			}
			if s.LastSlipAt != nil {
				fmt.Fprintf(&b, "last_slip: %s\n", s.LastSlipAt.UTC().Format("2006-01-02"))
			}
		} else {
			b.WriteString("day_count: hidden by the user, do not state any number of days\n")
		}
		fmt.Fprintf(&b, "slips_total: %d\n", s.SlipCount)
		fmt.Fprintf(&b, "slips_last_60_days: %d\n", s.Slips60d)
		fmt.Fprintf(&b, "urges_last_30_days: %d\n", s.Urges30d)
		b.WriteString("</tracker>\n")
	}
	return strings.TrimSpace(b.String())
}

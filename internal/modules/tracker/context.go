package tracker

import (
	"context"
	"fmt"
	"strings"

	"github.com/ridwanafazn/sela-server/internal/shared/prompttext"
)

// ContextGate says whether AI features (the Companion and insights) may read
// this user's trackers.
type ContextGate interface {
	TrackerContextAllowed(ctx context.Context, userID string) (bool, error)
}

// WithContextGate sets who decides if trackers may reach the model. With no
// gate set, they never do.
func (s *Service) WithContextGate(gate ContextGate) *Service {
	s.gate = gate
	return s
}

// CompanionContext returns the block of tracker facts for the Companion prompt.
// See AIContext.
func (s *Service) CompanionContext(ctx context.Context, userID string) (string, error) {
	return s.AIContext(ctx, userID)
}

// AIContext returns the block of tracker facts for a model prompt (the
// Companion and insights), or "" when the user has not allowed it, has no
// tracker, or a lookup failed. It fails closed: a habit someone is trying to
// stop is sensitive.
func (s *Service) AIContext(ctx context.Context, userID string) (string, error) {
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

// habitWords are plain names for the model. The stored codes (social_media,
// adult_content) read as jargon, and the model repeats what it is given.
var habitWords = map[string]string{
	"smoking": "smoking", "vaping": "vaping", "alcohol": "alcohol",
	"gambling": "online gambling", "adult_content": "adult content",
	"gaming": "gaming", "social_media": "social media",
	"substances": "drugs or medication", "shopping": "impulsive shopping",
	"food": "sugar and food", KindOther: "another habit",
}

func habitWord(kind string) string {
	if word, ok := habitWords[kind]; ok {
		return word
	}
	return "a habit"
}

func aimWords(goal string) string {
	if goal == GoalReduce {
		return "wants to cut down"
	}
	return "wants to stop"
}

// ContextBlock renders tracker facts for the model in plain words: the habit,
// the aim, and counts, never the user's own notes. A tracker whose count the
// user hid carries no day figure and no date that would give one back, so the
// Companion cannot read out what the app chose not to show. Every word the user
// wrote (a name) is escaped.
func ContextBlock(views []View) string {
	var b strings.Builder
	for _, v := range views {
		fmt.Fprintf(&b, "<tracker habit=%q aim=%q", habitWord(v.Kind), aimWords(v.Goal))
		if v.Name != nil {
			fmt.Fprintf(&b, " name=%q", prompttext.Escape(prompttext.TruncateRunes(*v.Name, maxNameRunes)))
		}
		b.WriteString(">\n")

		s := v.Summary
		if v.ShowDays {
			fmt.Fprintf(&b, "started tracking: %s\n", v.StartedAt.UTC().Format("2006-01-02"))
			fmt.Fprintf(&b, "days tracked: %d\n", s.TotalDays)
			if s.CurrentRunDays != nil {
				fmt.Fprintf(&b, "days since the start or the last restart: %d\n", *s.CurrentRunDays)
			}
			if s.LongestRunDays != nil {
				fmt.Fprintf(&b, "longest stretch: %d days\n", *s.LongestRunDays)
			}
			if s.LastSlipAt != nil {
				fmt.Fprintf(&b, "last restart: %s\n", s.LastSlipAt.UTC().Format("2006-01-02"))
			}
		} else {
			b.WriteString("days: hidden by the user, do not state any number of days\n")
		}
		fmt.Fprintf(&b, "times restarted, in total: %d\n", s.SlipCount)
		fmt.Fprintf(&b, "times restarted, last 60 days: %d\n", s.Slips60d)
		fmt.Fprintf(&b, "urges noted, last 30 days: %d\n", s.Urges30d)
		b.WriteString("</tracker>\n")
	}
	return strings.TrimSpace(b.String())
}

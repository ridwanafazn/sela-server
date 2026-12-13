package insight

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ridwanafazn/sela-server/internal/shared/prompttext"
)

const (
	earlierInsightLimit = 5
	stepLimit           = 10
	maxEfforts          = 3
	maxEffortRunes      = 200
	maxHistoryRunes     = 300
)

// EarlierInsight is one insight the person was already given.
type EarlierInsight struct {
	Title     string
	Summary   string
	Efforts   *string
	Action    *string
	Note      *string
	CreatedAt time.Time
}

// PastStep is one thing the person chose to try.
type PastStep struct {
	Text      string
	Status    string
	Note      *string
	CreatedAt time.Time
}

// EarlierInsights returns the newest kept insights with the latest feedback.
// One that cites a deleted source is left out: its text came from that source.
func (r *Repository) EarlierInsights(ctx context.Context, userID string, limit int) ([]EarlierInsight, error) {
	var records []EarlierInsight
	if err := r.db.WithContext(ctx).Raw(
		`SELECT i.title, i.summary, i.efforts::text AS efforts, f.action, f.note, i.created_at
		 FROM insights i
		 LEFT JOIN LATERAL (
		     SELECT action, note FROM insight_feedback
		     WHERE insight_id = i.id ORDER BY created_at DESC, id DESC LIMIT 1
		 ) f ON true
		 WHERE i.user_id = ? AND i.deleted_at IS NULL
		   AND NOT EXISTS (
		     SELECT 1 FROM insight_evidence e
		     WHERE e.insight_id = i.id AND e.source_deleted_at IS NOT NULL
		   )
		 ORDER BY i.created_at DESC, i.id DESC
		 LIMIT ?`,
		userID, limit,
	).Scan(&records).Error; err != nil {
		return nil, fmt.Errorf("load earlier insights: %w", err)
	}
	return records, nil
}

// RecentSteps returns the newest steps the person kept.
func (r *Repository) RecentSteps(ctx context.Context, userID string, limit int) ([]PastStep, error) {
	var records []PastStep
	if err := r.db.WithContext(ctx).Raw(
		`SELECT text, status, note, created_at FROM steps
		 WHERE user_id = ? ORDER BY updated_at DESC, id DESC LIMIT ?`,
		userID, limit,
	).Scan(&records).Error; err != nil {
		return nil, fmt.Errorf("load steps: %w", err)
	}
	return records, nil
}

func historyText(value string) string {
	return prompttext.Escape(truncateRunes(strings.Join(strings.Fields(value), " "), maxHistoryRunes))
}

func earlierBlock(records []EarlierInsight) string {
	var out strings.Builder
	for _, record := range records {
		feedback := "none"
		if record.Action != nil {
			feedback = map[string]string{"confirm": "confirmed", "correct": "corrected", "reject": "rejected"}[*record.Action]
		}
		fmt.Fprintf(&out, "- %s | feedback: %s | %s: %s",
			record.CreatedAt.Format("2006-01-02"), feedback,
			historyText(record.Title), historyText(record.Summary))
		if efforts := decodeEfforts(record.Efforts); len(efforts) > 0 {
			fmt.Fprintf(&out, " | suggested: %s", historyText(strings.Join(efforts, "; ")))
		}
		if record.Note != nil {
			fmt.Fprintf(&out, " | their note: %s", historyText(*record.Note))
		}
		out.WriteString("\n")
	}
	return strings.TrimSpace(out.String())
}

func stepsBlock(records []PastStep) string {
	var out strings.Builder
	for _, record := range records {
		status := map[string]string{"open": "open", "done": "done", "dropped": "let go"}[record.Status]
		fmt.Fprintf(&out, "- %s | %s | %s", record.CreatedAt.Format("2006-01-02"), status, historyText(record.Text))
		if record.Note != nil {
			fmt.Fprintf(&out, " | their note: %s", historyText(*record.Note))
		}
		out.WriteString("\n")
	}
	return strings.TrimSpace(out.String())
}

// readEfforts keeps the usable efforts from a model answer and drops the rest.
func readEfforts(raw json.RawMessage) []string {
	var items []any
	if json.Unmarshal(raw, &items) != nil {
		return nil
	}
	efforts := make([]string, 0, maxEfforts)
	for _, item := range items {
		text, ok := item.(string)
		text = strings.Join(strings.Fields(text), " ")
		if !ok || text == "" {
			continue
		}
		efforts = append(efforts, truncateRunes(text, maxEffortRunes))
		if len(efforts) == maxEfforts {
			break
		}
	}
	return efforts
}

func encodeEfforts(raw json.RawMessage) *string {
	efforts := readEfforts(raw)
	if len(efforts) == 0 {
		return nil
	}
	encoded, err := json.Marshal(efforts)
	if err != nil {
		return nil
	}
	text := string(encoded)
	return &text
}

func decodeEfforts(stored *string) []string {
	if stored == nil {
		return []string{}
	}
	if efforts := readEfforts(json.RawMessage(*stored)); efforts != nil {
		return efforts
	}
	return []string{}
}

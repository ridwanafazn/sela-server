package insight

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/platform/aiusage"
	"github.com/ridwanafazn/sela-server/internal/platform/reference"
	"github.com/ridwanafazn/sela-server/internal/platform/safety"
	"github.com/ridwanafazn/sela-server/internal/shared/prompttext"
	"github.com/ridwanafazn/sela-server/prompts"
)

const (
	// Room for a model that reasons before its short answer.
	lensMaxTokens = 1500
	lensTimeout   = 30 * time.Second
	maxLensRunes  = 1200
)

// LensView is the theory behind an insight and what it was written from.
type LensView struct {
	Text       string           `json:"text"`
	References []reference.View `json:"references"`
}

// WithReferences lets an insight name the theory behind it, from published
// material.
func (s *GenerationService) WithReferences(finder reference.Finder) *GenerationService {
	s.references = finder
	return s
}

// lens is optional: any failure, any sign of risk, or nothing found leaves the
// insight as it is.
func (s *GenerationService) lens(
	ctx context.Context,
	jobID, userID, language string,
	output *insightOutput,
	sources []SourceRecord,
) *string {
	if s.references == nil {
		return nil
	}
	for _, source := range sources {
		if safety.Assess(source.Content).Level != safety.LevelNone {
			return nil
		}
	}
	ctx, cancel := context.WithTimeout(ctx, lensTimeout)
	defer cancel()

	reflection := "<reflection>\n" + prompttext.Escape(output.Summary+"\n"+output.Interpretation) + "\n</reflection>"
	answer := s.ask(ctx, jobID, userID, aiusage.OperationReferenceTerm, prompts.ReferenceTermV1, reflection)
	term := reference.CleanTerm(answer)
	if term == "" {
		return nil
	}
	found := s.references.Find(ctx, term)
	if len(found) == 0 {
		return nil
	}

	var material strings.Builder
	material.WriteString(reflection + "\n")
	for _, item := range found {
		fmt.Fprintf(&material, "<reference title=%q authors=%q year=\"%d\">\n%s\n</reference>\n",
			prompttext.Escape(item.Title), prompttext.Escape(item.Authors), item.Year, prompttext.Escape(item.Summary))
	}
	system := strings.ReplaceAll(prompts.InsightLensV1, "{{LANGUAGE}}", language)
	text := strings.TrimSpace(s.ask(ctx, jobID, userID, aiusage.OperationInsight, system, material.String()))
	if text == "" || strings.EqualFold(strings.Trim(text, "."), "none") {
		return nil
	}
	encoded, err := json.Marshal(LensView{Text: truncateRunes(text, maxLensRunes), References: reference.Views(found)})
	if err != nil {
		return nil
	}
	value := string(encoded)
	return &value
}

// ask runs one short model call and returns "" when it fails.
func (s *GenerationService) ask(ctx context.Context, jobID, userID, operation, system, content string) string {
	started := time.Now()
	response, err := ai.GenerateWhole(ctx, s.llm, ai.GenerateRequest{
		Model:           s.model,
		System:          system,
		Messages:        []ai.Message{{Role: ai.RoleUser, Content: content}},
		MaxTokens:       lensMaxTokens,
		ReasoningEffort: "low",
	})
	if s.usage != nil {
		event := aiusage.Event{
			UserID:    userID,
			Operation: operation,
			Provider:  s.provider,
			Model:     s.model,
			Latency:   time.Since(started),
			Success:   err == nil,
		}
		if response != nil {
			event.InputTokens, event.OutputTokens = response.Usage.InputTokens, response.Usage.OutputTokens
		}
		if err != nil {
			event.ErrorCategory = ai.ErrorCategory(err)
		}
		s.usage.Record(ctx, event)
	}
	if err != nil {
		s.log.WarnContext(ctx, "insight lens call failed",
			slog.String("job_id", jobID), slog.String("error_category", ai.ErrorCategory(err)))
		return ""
	}
	return response.Content
}

func decodeLens(stored *string) *LensView {
	if stored == nil {
		return nil
	}
	var lens LensView
	if json.Unmarshal([]byte(*stored), &lens) != nil || lens.Text == "" {
		return nil
	}
	return &lens
}

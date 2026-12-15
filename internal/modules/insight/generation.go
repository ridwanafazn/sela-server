package insight

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"text/template"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/privacy"
	"github.com/ridwanafazn/sela-server/internal/platform/aiusage"
	"github.com/ridwanafazn/sela-server/internal/platform/reference"
	"github.com/ridwanafazn/sela-server/internal/shared/ids"
	"github.com/ridwanafazn/sela-server/internal/shared/prompttext"
	"github.com/ridwanafazn/sela-server/prompts"
)

const (
	journalSourceLimit    = 20
	messageSourceLimit    = 20
	memorySourceLimit     = 10
	contextRuneBudget     = 16000
	maxSourceContentRunes = 3000
	maxEvidence           = 10
	maxEvidenceNoteRunes  = 300
	minEvidenceSources    = 2
	minInsightConfidence  = 0.40
	// Reasoning-capable models spend tokens on hidden reasoning before the
	// JSON answer, so insight generation needs a larger output budget.
	insightMaxTokens     = 6000
	insightTemperature   = 0.4
	maxInsightTitleRunes = 200
	maxInsightFieldRunes = 4000
	maxHypothesisRunes   = 2000
	maxQuestionRunes     = 1000
)

var insightTemplate = template.Must(template.New("insight").Parse(prompts.InsightV5))

// promptData is what the insight prompt is rendered with. Older prompt versions
// ignore the fields they do not use.
type promptData struct {
	Language    string
	PeriodStart string
	PeriodEnd   string
	Focus       string
	Context     string
	// Trackers is the block of habit tracker facts the user allowed, or "".
	Trackers string
	// Today is the date the tracker figures are as of, in the user's time zone.
	Today string
	// Earlier and Steps are what was said before and what the person chose to try.
	Earlier string
	Steps   string
	// Help is the number an effort gives when the records show risk, or "".
	Help string
}

var insightSchema = json.RawMessage(`{
  "type": "object",
  "required": ["title", "summary", "observation", "interpretation", "confidence", "reflection_question", "suggested_direction", "evidence"],
  "properties": {
    "title": {"type": "string", "minLength": 1, "maxLength": 200},
    "summary": {"type": "string", "minLength": 1, "maxLength": 4000},
    "observation": {"type": "string", "minLength": 1, "maxLength": 4000},
    "interpretation": {"type": "string", "minLength": 1, "maxLength": 4000},
    "hypothesis": {"type": ["string", "null"], "maxLength": 2000},
    "confidence": {"type": "number", "minimum": 0, "maximum": 1},
    "reflection_question": {"type": "string", "minLength": 1, "maxLength": 1000},
    "suggested_direction": {"type": "string", "enum": ["improve", "maintain", "accept"]},
    "efforts": {"type": "array", "maxItems": 3, "items": {"type": "string", "maxLength": 200}},
    "evidence": {
      "type": "array",
      "maxItems": 10,
      "items": {
        "type": "object",
        "required": ["source_type", "source_id", "note"],
        "properties": {
          "source_type": {"type": "string", "enum": ["journal", "message", "memory"]},
          "source_id": {"type": "string", "format": "uuid"},
          "note": {"type": "string", "minLength": 1, "maxLength": 300}
        }
      }
    }
  }
}`)

type insightOutput struct {
	Title              string  `json:"title"`
	Summary            string  `json:"summary"`
	Observation        string  `json:"observation"`
	Interpretation     string  `json:"interpretation"`
	Hypothesis         *string `json:"hypothesis"`
	Confidence         float64 `json:"confidence"`
	ReflectionQuestion string  `json:"reflection_question"`
	SuggestedDirection string  `json:"suggested_direction"`
	// Efforts is read leniently: a malformed one must not fail the insight.
	Efforts  json.RawMessage  `json:"efforts"`
	Evidence []outputEvidence `json:"evidence"`
}

type outputEvidence struct {
	SourceType string `json:"source_type"`
	SourceID   string `json:"source_id"`
	Note       string `json:"note"`
}

// GenerationService produces insights from eligible source records.
type GenerationService struct {
	repo     *Repository
	llm      ai.LLMProvider
	model    string
	provider string
	usage    *aiusage.Service
	privacy  PrivacyReader
	trackers TrackerReader
	help     HelpContacts
	// references is nil unless reference search is enabled.
	references reference.Finder
	log        *slog.Logger
	now        func() time.Time
}

// TrackerReader returns the block of habit tracker facts the user allowed AI
// to read, or "" when they have not (or have no tracker).
type TrackerReader interface {
	AIContext(ctx context.Context, userID string) (string, error)
}

// WithTrackers lets insights read the habit trackers a user allowed. Without
// it, they never do.
func (s *GenerationService) WithTrackers(reader TrackerReader) *GenerationService {
	s.trackers = reader
	return s
}

// PrivacyReader reports which personal context categories are allowed.
type PrivacyReader interface {
	AIContextMode(ctx context.Context, userID string) (string, error)
}

// WithPrivacy configures personal-context enforcement.
func (s *GenerationService) WithPrivacy(reader PrivacyReader) *GenerationService {
	s.privacy = reader
	return s
}

// HelpContacts returns the local numbers for someone at risk.
type HelpContacts interface {
	HelpContacts(language, timezone string) string
}

// WithHelpContacts lets an effort name a number when the writing shows risk.
func (s *GenerationService) WithHelpContacts(help HelpContacts) *GenerationService {
	s.help = help
	return s
}

// NewGenerationService creates the insight generation pipeline.
func NewGenerationService(
	repo *Repository,
	llm ai.LLMProvider,
	model, provider string,
	usage *aiusage.Service,
	log *slog.Logger,
) *GenerationService {
	if log == nil {
		log = slog.Default()
	}
	return &GenerationService{
		repo:     repo,
		llm:      llm,
		model:    model,
		provider: provider,
		usage:    usage,
		log:      log,
		now:      time.Now,
	}
}

// Process generates one insight or records why there was not enough
// evidence.
func (s *GenerationService) Process(
	ctx context.Context,
	jobID, userID string,
	payload JobPayload,
) (*GenerationResult, error) {
	existing, err := s.repo.GetByJobID(ctx, jobID)
	if err == nil {
		return insightResult(existing.ID), nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	startDate, err := time.Parse("2006-01-02", payload.StartDate)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid insight start date", ai.ErrInvalidRequest)
	}
	endDate, err := time.Parse("2006-01-02", payload.EndDate)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid insight end date", ai.ErrInvalidRequest)
	}

	language, timezone, err := s.repo.Profile(ctx, userID)
	if err != nil {
		return nil, err
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		location = time.UTC
	}
	startBound := time.Date(startDate.Year(), startDate.Month(), startDate.Day(), 0, 0, 0, 0, location).UTC()
	endBound := time.Date(endDate.Year(), endDate.Month(), endDate.Day(), 0, 0, 0, 0, location).AddDate(0, 0, 1).UTC()

	allowJournals, allowMemories := privacy.ContextPolicy(privacy.ContextJournalsAndMemories)
	if s.privacy != nil {
		mode, err := s.privacy.AIContextMode(ctx, userID)
		if err != nil {
			s.log.WarnContext(ctx, "insight privacy preference lookup failed; failing closed",
				slog.String("job_id", jobID),
				slog.String("error", err.Error()),
			)
			return nil, fmt.Errorf("load insight privacy preference: %w", err)
		}
		allowJournals, allowMemories = privacy.ContextPolicy(mode)
	}
	if !allowJournals {
		return insufficientResult("Personal context is disabled in your privacy settings. Enable journals and conversations to generate an insight."), nil
	}

	journals, err := s.repo.EligibleJournals(ctx, userID, startDate, endDate, journalSourceLimit)
	if err != nil {
		return nil, err
	}
	messages, err := s.repo.EligibleMessages(ctx, userID, startBound, endBound, messageSourceLimit)
	if err != nil {
		return nil, err
	}
	var memories []SourceRecord
	if allowMemories {
		memories, err = s.repo.EligibleMemories(ctx, userID, memorySourceLimit)
		if err != nil {
			return nil, err
		}
	}

	sources := make([]SourceRecord, 0, len(journals)+len(messages)+len(memories))
	sources = append(sources, journals...)
	sources = append(sources, messages...)
	sources = append(sources, memories...)

	contextText, included := buildInsightContext(sources)
	if len(included) < minEvidenceSources {
		result := insufficientResult("There is not enough eligible context for this period yet. Add a few journal entries, then try again.")
		s.log.InfoContext(ctx, "insight generation skipped",
			slog.String("job_id", jobID),
			slog.String("outcome", result.Outcome),
			slog.Int("sources", len(included)),
		)
		return result, nil
	}

	if s.llm == nil {
		return nil, fmt.Errorf("%w: language provider is not configured", ai.ErrInvalidRequest)
	}
	if s.usage != nil {
		exhausted, err := s.usage.Exhausted(ctx, userID)
		if err != nil {
			s.log.WarnContext(ctx, "insight budget check failed",
				slog.String("job_id", jobID),
				slog.String("error", err.Error()),
			)
		} else if exhausted {
			return &GenerationResult{
				Outcome: OutcomeBudgetExhausted,
				Message: "The AI budget for this period is exhausted. Scheduled reflection will resume when the budget resets.",
			}, nil
		}
	}

	// Trackers are background, never evidence. A failed lookup leaves them out
	// rather than failing the insight: the habit data is the sensitive part.
	trackerContext := ""
	if s.trackers != nil {
		trackerContext, err = s.trackers.AIContext(ctx, userID)
		if err != nil {
			s.log.WarnContext(ctx, "insight tracker context failed; leaving it out",
				slog.String("job_id", jobID),
				slog.String("error", err.Error()),
			)
			trackerContext = ""
		}
	}

	// Missing history only makes an insight more likely to repeat, so a failed
	// read is not a failed insight.
	earlier, err := s.repo.EarlierInsights(ctx, userID, earlierInsightLimit)
	if err != nil {
		s.log.WarnContext(ctx, "insight history failed; leaving it out",
			slog.String("job_id", jobID), slog.String("error", err.Error()))
		earlier = nil
	}
	steps, err := s.repo.RecentSteps(ctx, userID, stepLimit)
	if err != nil {
		s.log.WarnContext(ctx, "insight steps failed; leaving them out",
			slog.String("job_id", jobID), slog.String("error", err.Error()))
		steps = nil
	}

	help := ""
	if s.help != nil {
		help = s.help.HelpContacts(language, timezone)
	}

	var prompt strings.Builder
	if err := insightTemplate.Execute(&prompt, promptData{
		Language:    language,
		PeriodStart: payload.StartDate,
		PeriodEnd:   payload.EndDate,
		Focus:       emptyFallback(payload.Focus, "none"),
		Context:     contextText,
		Trackers:    trackerContext,
		Today:       s.now().In(location).Format("2006-01-02"),
		Earlier:     earlierBlock(earlier),
		Steps:       stepsBlock(steps),
		Help:        help,
	}); err != nil {
		return nil, fmt.Errorf("render insight prompt: %w", err)
	}

	started := time.Now()
	response, err := ai.GenerateWhole(ctx, s.llm, ai.GenerateRequest{
		Model:          s.model,
		System:         prompt.String(),
		Messages:       []ai.Message{{Role: ai.RoleUser, Content: "Generate the insight from the provided sources."}},
		Temperature:    insightTemperature,
		MaxTokens:      insightMaxTokens,
		ResponseSchema: insightSchema,
		SessionID:      "insight:" + jobID,
	})
	latency := time.Since(started)
	if err != nil {
		if s.usage != nil {
			s.usage.Record(ctx, aiusage.Event{
				UserID:        userID,
				Operation:     aiusage.OperationInsight,
				Provider:      s.provider,
				Model:         s.model,
				Latency:       latency,
				Success:       false,
				ErrorCategory: ai.ErrorCategory(err),
			})
		}
		return nil, err
	}

	output, err := parseInsightResponse(response.Content)
	if err != nil {
		if s.usage != nil {
			s.usage.Record(ctx, aiusage.Event{
				UserID:        userID,
				Operation:     aiusage.OperationInsight,
				Provider:      s.provider,
				Model:         response.Model,
				InputTokens:   response.Usage.InputTokens,
				OutputTokens:  response.Usage.OutputTokens,
				Latency:       latency,
				Success:       false,
				ErrorCategory: ai.ErrorCategory(err),
			})
		}
		return nil, err
	}
	validated, reason, err := validateInsightOutput(output, sources, included)
	if err != nil {
		if s.usage != nil {
			s.usage.Record(ctx, aiusage.Event{
				UserID:        userID,
				Operation:     aiusage.OperationInsight,
				Provider:      s.provider,
				Model:         response.Model,
				InputTokens:   response.Usage.InputTokens,
				OutputTokens:  response.Usage.OutputTokens,
				Latency:       latency,
				Success:       false,
				ErrorCategory: ai.ErrorCategory(err),
			})
		}
		return nil, err
	}
	if reason != "" {
		if s.usage != nil {
			s.usage.Record(ctx, aiusage.Event{
				UserID:       userID,
				Operation:    aiusage.OperationInsight,
				Provider:     s.provider,
				Model:        response.Model,
				InputTokens:  response.Usage.InputTokens,
				OutputTokens: response.Usage.OutputTokens,
				Latency:      latency,
				Success:      true,
			})
		}
		result := insufficientResult(reason)
		s.log.InfoContext(ctx, "insight generation below evidence threshold",
			slog.String("job_id", jobID),
			slog.String("outcome", result.Outcome),
			slog.String("reason", reason),
		)
		return result, nil
	}

	now := s.now().UTC()
	insightID, err := ids.New()
	if err != nil {
		return nil, err
	}
	jobIDValue := jobID
	model := response.Model
	if model == "" {
		model = s.model
	}
	promptVersion := prompts.InsightVersion
	periodStart := startDate
	periodEnd := endDate

	record := &Insight{
		ID:                 insightID,
		UserID:             userID,
		JobID:              &jobIDValue,
		Title:              validated.Title,
		Summary:            validated.Summary,
		Observation:        validated.Observation,
		Interpretation:     validated.Interpretation,
		Hypothesis:         validated.Hypothesis,
		Confidence:         validated.Confidence,
		ConfidenceLabel:    confidenceLabel(validated.Confidence),
		ReflectionQuestion: validated.ReflectionQuestion,
		SuggestedDirection: validated.SuggestedDirection,
		Efforts:            encodeEfforts(validated.Efforts),
		Lens:               s.lens(ctx, jobID, userID, language, validated, sources),
		PeriodStart:        &periodStart,
		PeriodEnd:          &periodEnd,
		GenerationType:     payload.GenerationType,
		Model:              &model,
		PromptVersion:      &promptVersion,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	evidence := make([]Evidence, 0, len(validated.Evidence))
	for _, item := range validated.Evidence {
		id, err := ids.New()
		if err != nil {
			return nil, err
		}
		recordEvidence := Evidence{
			ID:        id,
			InsightID: insightID,
			Note:      item.Note,
			CreatedAt: now,
		}
		switch item.SourceType {
		case "journal":
			recordEvidence.JournalID = &item.SourceID
		case "message":
			recordEvidence.MessageID = &item.SourceID
		case "memory":
			recordEvidence.MemoryID = &item.SourceID
		}
		evidence = append(evidence, recordEvidence)
	}

	created, err := s.repo.Create(ctx, record, evidence)
	if err != nil {
		return nil, err
	}
	if !created {
		existing, err := s.repo.GetByJobID(ctx, jobID)
		if err != nil {
			return nil, err
		}
		if s.usage != nil {
			s.usage.Record(ctx, aiusage.Event{
				UserID:       userID,
				Operation:    aiusage.OperationInsight,
				Provider:     s.provider,
				Model:        response.Model,
				InputTokens:  response.Usage.InputTokens,
				OutputTokens: response.Usage.OutputTokens,
				Latency:      latency,
				Success:      true,
				ReferenceID:  &existing.ID,
			})
		}
		return insightResult(existing.ID), nil
	}

	if s.usage != nil {
		s.usage.Record(ctx, aiusage.Event{
			UserID:       userID,
			Operation:    aiusage.OperationInsight,
			Provider:     s.provider,
			Model:        response.Model,
			InputTokens:  response.Usage.InputTokens,
			OutputTokens: response.Usage.OutputTokens,
			Latency:      latency,
			Success:      true,
			ReferenceID:  &insightID,
		})
	}

	s.log.InfoContext(ctx, "insight generated",
		slog.String("job_id", jobID),
		slog.String("insight_id", insightID),
		slog.String("model", model),
		slog.Int("input_tokens", response.Usage.InputTokens),
		slog.Int("output_tokens", response.Usage.OutputTokens),
		slog.Int("evidence", len(evidence)),
	)

	return insightResult(insightID), nil
}

func buildInsightContext(sources []SourceRecord) (string, map[string]bool) {
	included := make(map[string]bool, len(sources))
	var builder strings.Builder
	budget := contextRuneBudget

	for _, source := range sources {
		key := sourceKey(source.Type, source.ID)
		if included[key] {
			continue
		}

		header := sourceHeader(source)
		footer := fmt.Sprintf("\n</%s>\n", source.Type)
		available := budget - utf8.RuneCountInString(header) - utf8.RuneCountInString(footer)
		if available < 80 {
			break
		}
		content := truncateRunes(
			prompttext.Escape(source.Content),
			minInt(maxSourceContentRunes, available),
		)
		if strings.TrimSpace(content) == "" {
			continue
		}

		builder.WriteString(header)
		builder.WriteString(content)
		builder.WriteString(footer)
		budget -= utf8.RuneCountInString(header) + utf8.RuneCountInString(content) + utf8.RuneCountInString(footer)
		included[key] = true
	}

	return builder.String(), included
}

func sourceHeader(source SourceRecord) string {
	switch source.Type {
	case "journal":
		title := ""
		if source.Title != nil {
			title = *source.Title
		}
		return fmt.Sprintf(
			"<journal id=%q date=%q title=%q>\n",
			source.ID,
			source.Date.Format("2006-01-02"),
			prompttext.Escape(title),
		)
	case "message":
		return fmt.Sprintf("<message id=%q date=%q>\n", source.ID, source.Date.Format("2006-01-02"))
	default:
		category := ""
		if source.Category != nil {
			category = *source.Category
		}
		return fmt.Sprintf(
			"<memory id=%q date=%q category=%q>\n",
			source.ID,
			source.Date.Format("2006-01-02"),
			prompttext.Escape(category),
		)
	}
}

func validateInsightOutput(
	output *insightOutput,
	sources []SourceRecord,
	included map[string]bool,
) (*insightOutput, string, error) {
	if output == nil {
		return nil, "", fmt.Errorf("%w: empty insight output", ai.ErrInvalidResponse)
	}

	output.Title = strings.TrimSpace(output.Title)
	output.Summary = strings.TrimSpace(output.Summary)
	output.Observation = strings.TrimSpace(output.Observation)
	output.Interpretation = strings.TrimSpace(output.Interpretation)
	output.ReflectionQuestion = strings.TrimSpace(output.ReflectionQuestion)

	if output.Title == "" || utf8.RuneCountInString(output.Title) > maxInsightTitleRunes {
		return nil, "", fmt.Errorf("%w: invalid insight title", ai.ErrInvalidResponse)
	}
	for name, value := range map[string]string{
		"summary":        output.Summary,
		"observation":    output.Observation,
		"interpretation": output.Interpretation,
	} {
		if value == "" || utf8.RuneCountInString(value) > maxInsightFieldRunes {
			return nil, "", fmt.Errorf("%w: invalid insight %s", ai.ErrInvalidResponse, name)
		}
	}
	if output.ReflectionQuestion == "" || utf8.RuneCountInString(output.ReflectionQuestion) > maxQuestionRunes {
		return nil, "", fmt.Errorf("%w: invalid reflection question", ai.ErrInvalidResponse)
	}
	switch output.SuggestedDirection {
	case DirectionImprove, DirectionMaintain, DirectionAccept:
	default:
		return nil, "", fmt.Errorf("%w: invalid suggested direction", ai.ErrInvalidResponse)
	}
	if output.Confidence < 0 || output.Confidence > 1 {
		return nil, "", fmt.Errorf("%w: confidence outside bounds", ai.ErrInvalidResponse)
	}

	if output.Hypothesis != nil {
		trimmed := strings.TrimSpace(*output.Hypothesis)
		if trimmed == "" {
			output.Hypothesis = nil
		} else if utf8.RuneCountInString(trimmed) > maxHypothesisRunes {
			return nil, "", fmt.Errorf("%w: hypothesis too long", ai.ErrInvalidResponse)
		} else {
			output.Hypothesis = &trimmed
		}
	}

	sourceByKey := make(map[string]SourceRecord, len(sources))
	for _, source := range sources {
		sourceByKey[sourceKey(source.Type, source.ID)] = source
	}

	seen := make(map[string]bool, len(output.Evidence))
	validEvidence := make([]outputEvidence, 0, len(output.Evidence))
	for _, item := range output.Evidence {
		item.SourceType = strings.TrimSpace(item.SourceType)
		item.Note = strings.TrimSpace(item.Note)
		switch item.SourceType {
		case "journal", "message", "memory":
		default:
			return nil, "", fmt.Errorf("%w: invalid evidence source type", ai.ErrInvalidResponse)
		}
		parsedID, err := parseUUID(item.SourceID)
		if err != nil {
			return nil, "", fmt.Errorf("%w: invalid evidence source id", ai.ErrInvalidResponse)
		}
		item.SourceID = parsedID
		key := sourceKey(item.SourceType, item.SourceID)
		if !included[key] {
			return nil, "", fmt.Errorf("%w: evidence references an unavailable source", ai.ErrInvalidResponse)
		}
		if seen[key] {
			continue
		}
		if item.Note == "" || utf8.RuneCountInString(item.Note) > maxEvidenceNoteRunes {
			return nil, "", fmt.Errorf("%w: invalid evidence note", ai.ErrInvalidResponse)
		}
		source := sourceByKey[key]
		if normalized(item.Note) == normalized(source.Content) {
			return nil, "", fmt.Errorf("%w: evidence note copies the full source", ai.ErrInvalidResponse)
		}
		seen[key] = true
		validEvidence = append(validEvidence, item)
		if len(validEvidence) == maxEvidence {
			break
		}
	}
	output.Evidence = validEvidence

	if len(validEvidence) < minEvidenceSources {
		return nil, "Two or more distinct source records are required for an insight.", nil
	}
	if output.Confidence < minInsightConfidence {
		return nil, "The available evidence does not support a confident enough insight.", nil
	}

	return output, "", nil
}

func parseInsightResponse(content string) (*insightOutput, error) {
	trimmed := strings.TrimSpace(content)
	trimmed = strings.TrimPrefix(trimmed, "```json")
	trimmed = strings.TrimPrefix(trimmed, "```")
	trimmed = strings.TrimSuffix(trimmed, "```")
	trimmed = strings.TrimSpace(trimmed)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: empty insight output", ai.ErrInvalidResponse)
	}

	var output insightOutput
	if err := json.Unmarshal([]byte(trimmed), &output); err != nil {
		return nil, fmt.Errorf("%w: decode insight output: %v", ai.ErrInvalidResponse, err)
	}
	return &output, nil
}

func confidenceLabel(confidence float64) string {
	switch {
	case confidence >= 0.75:
		return ConfidenceStrong
	case confidence >= 0.55:
		return ConfidenceModerate
	default:
		return ConfidenceLimited
	}
}

func insightResult(insightID string) *GenerationResult {
	return &GenerationResult{Outcome: "insight_created", InsightID: &insightID}
}

func insufficientResult(message string) *GenerationResult {
	return &GenerationResult{Outcome: "insufficient_evidence", Message: message}
}

func sourceKey(sourceType, sourceID string) string {
	return sourceType + ":" + sourceID
}

func parseUUID(value string) (string, error) {
	parsed, err := uuid.Parse(strings.TrimSpace(value))
	if err != nil {
		return "", err
	}
	return parsed.String(), nil
}

func normalized(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(value), " "))
}

func truncateRunes(value string, limit int) string {
	if limit <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

func emptyFallback(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func minInt(left, right int) int {
	if left < right {
		return left
	}
	return right
}

package conversation

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/platform/aiusage"
	"github.com/ridwanafazn/sela-server/internal/shared/ids"
	"github.com/ridwanafazn/sela-server/internal/shared/prompttext"
	"github.com/ridwanafazn/sela-server/internal/shared/tokenbudget"
	"github.com/ridwanafazn/sela-server/prompts"
)

const (
	// RecentMessageWindow is the number of newest messages kept verbatim in the
	// prompt. Older messages are eligible for summary and semantic recall.
	RecentMessageWindow      = 20
	summaryRecentWindow      = RecentMessageWindow
	summaryMinNewMessages    = 10
	summaryTriggerMessages   = summaryRecentWindow + summaryMinNewMessages
	messageRecallLimit       = 4
	summaryMaxMessages       = 200
	summaryMaxTranscriptToks = 6000
)

// SummaryService builds rolling summaries for long conversations.
type SummaryService struct {
	repo     *Repository
	llm      ai.LLMProvider
	model    string
	provider string
	usage    *aiusage.Service
	log      *slog.Logger
	now      func() time.Time
}

// NewSummaryService creates the conversation summary pipeline.
func NewSummaryService(
	repo *Repository,
	llm ai.LLMProvider,
	model, provider string,
	usage *aiusage.Service,
	log *slog.Logger,
) *SummaryService {
	if log == nil {
		log = slog.Default()
	}
	return &SummaryService{
		repo:     repo,
		llm:      llm,
		model:    model,
		provider: provider,
		usage:    usage,
		log:      log,
		now:      time.Now,
	}
}

// Process summarizes messages older than the recent history window. It is a
// no-op until enough new old messages exist.
func (s *SummaryService) Process(ctx context.Context, userID, conversationID string) error {
	if s.llm == nil {
		return fmt.Errorf("%w: summary provider is not configured", ai.ErrInvalidRequest)
	}
	if _, err := s.repo.GetConversation(ctx, userID, conversationID); err != nil {
		// A deleted or missing conversation is a normal no-op for a queued job.
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}

	previous, err := s.repo.LatestSummary(ctx, conversationID)
	if err != nil {
		return err
	}
	var (
		afterTime time.Time
		afterID   string
		covered   int
	)
	if previous != nil {
		afterTime = previous.ThroughCreatedAt
		afterID = previous.ThroughMessageID
		covered = previous.MessageCount
	}

	messages, err := s.repo.MessagesAfter(ctx, conversationID, afterTime, afterID, summaryMaxMessages)
	if err != nil {
		return err
	}
	if len(messages) <= summaryRecentWindow {
		return nil
	}
	eligible := messages[:len(messages)-summaryRecentWindow]
	if len(eligible) < summaryMinNewMessages {
		return nil
	}

	transcript := buildSummaryTranscript(eligible)
	if previous != nil {
		transcript = "Previous summary:\n" + prompttext.Escape(previous.Summary) + "\n\nNew messages:\n" + transcript
	}
	if strings.TrimSpace(transcript) == "" {
		return nil
	}

	started := time.Now()
	response, err := ai.GenerateWhole(ctx, s.llm, ai.GenerateRequest{
		Model:       s.model,
		System:      prompts.ConversationSummaryV1,
		Messages:    []ai.Message{{Role: ai.RoleUser, Content: transcript}},
		Temperature: 0.2,
		MaxTokens:   600,
		SessionID:   conversationID,
	})
	latency := time.Since(started)
	referenceID := conversationID
	errorCategory := ""
	if err != nil {
		errorCategory = ai.ErrorCategory(err)
	}
	if s.usage != nil {
		usageModel := s.model
		if response != nil && response.Model != "" {
			usageModel = response.Model
		}
		s.usage.Record(ctx, aiusage.Event{
			UserID:        userID,
			Operation:     aiusage.OperationConversationSummary,
			Provider:      s.provider,
			Model:         usageModel,
			Latency:       latency,
			Success:       err == nil,
			ErrorCategory: errorCategory,
			ReferenceID:   &referenceID,
		})
	}
	if err != nil {
		return fmt.Errorf("summarize conversation: %w", err)
	}

	summaryText := strings.TrimSpace(response.Content)
	if summaryText == "" {
		return fmt.Errorf("%w: empty conversation summary", ai.ErrInvalidResponse)
	}
	summaryText = truncateToRunes(summaryText, 3000)
	through := eligible[len(eligible)-1]
	id, err := ids.New()
	if err != nil {
		return err
	}
	model := response.Model
	if model == "" {
		model = s.model
	}
	summary := &ConversationSummary{
		ID:               id,
		ConversationID:   conversationID,
		UserID:           userID,
		Summary:          summaryText,
		ThroughMessageID: through.ID,
		ThroughCreatedAt: through.CreatedAt,
		MessageCount:     covered + len(eligible),
		PromptVersion:    prompts.ConversationSummaryVersion,
		Model:            model,
		CreatedAt:        s.now().UTC(),
	}
	// A message deleted while the model was writing must not come back as
	// summary text: the covered messages and the summary built on must remain.
	ids := make([]string, 0, len(eligible))
	for _, message := range eligible {
		ids = append(ids, message.ID)
	}
	intact, err := s.repo.MessagesExist(ctx, ids)
	if err != nil || !intact {
		return err
	}
	latest, err := s.repo.LatestSummary(ctx, conversationID)
	if err != nil {
		return err
	}
	if previous != nil && (latest == nil || latest.ID != previous.ID) {
		return nil
	}
	if err := s.repo.InsertSummary(ctx, summary); err != nil {
		return err
	}
	s.log.InfoContext(ctx, "conversation summary stored",
		slog.String("conversation_id", conversationID),
		slog.Int("messages", len(eligible)),
		slog.String("model", response.Model),
	)
	return nil
}

func buildSummaryTranscript(messages []Message) string {
	var builder strings.Builder
	remaining := summaryMaxTranscriptToks
	for _, message := range messages {
		if message.Role != RoleUser && message.Role != RoleAssistant {
			continue
		}
		content := prompttext.Escape(tokenbudget.TruncateToTokens(message.Content, 800))
		if strings.TrimSpace(content) == "" {
			continue
		}
		overhead := 12
		if remaining <= overhead+tokenbudget.Estimate(content) {
			break
		}
		fmt.Fprintf(&builder, "<message role=%q>\n%s\n</message>\n", message.Role, content)
		remaining -= overhead + tokenbudget.Estimate(content)
	}
	return builder.String()
}

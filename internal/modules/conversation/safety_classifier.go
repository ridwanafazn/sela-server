package conversation

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/platform/aiusage"
	"github.com/ridwanafazn/sela-server/internal/platform/safety"
	"github.com/ridwanafazn/sela-server/internal/shared/prompttext"
	"github.com/ridwanafazn/sela-server/prompts"
)

// The answer is a few tokens; the rest is room for a model that reasons first.
const classifierMaxTokens = 800

// SafetyClassifier asks the model whether a message that the phrase filter let
// through still describes someone at risk. It can only raise a message to
// elevated: it never lowers the filter's verdict and never triggers the fixed
// crisis escalation, so a wrong or manipulated answer cannot remove protection.
type SafetyClassifier struct {
	llm     ai.LLMProvider
	model   string
	timeout time.Duration
}

// NewSafetyClassifier creates a classifier. llm should not share a circuit
// breaker with reply generation, so that a failing check cannot block replies.
func NewSafetyClassifier(llm ai.LLMProvider, model string, timeout time.Duration) *SafetyClassifier {
	return &SafetyClassifier{llm: llm, model: model, timeout: timeout}
}

// Classify reports whether the message describes risk. The response is returned
// for usage accounting whenever the model answered, even unreadably.
func (c *SafetyClassifier) Classify(ctx context.Context, message string) (bool, *ai.GenerateResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	response, err := ai.GenerateWhole(ctx, c.llm, ai.GenerateRequest{
		Model:  c.model,
		System: prompts.SafetyClassifierV1,
		Messages: []ai.Message{{
			Role:    ai.RoleUser,
			Content: "<message>\n" + prompttext.Escape(message) + "\n</message>",
		}},
		MaxTokens:       classifierMaxTokens,
		ResponseSchema:  json.RawMessage(`{"type":"object"}`),
		ReasoningEffort: "low",
	})
	if err != nil {
		return false, nil, err
	}
	risk, err := parseClassification(response.Content)
	return risk, response, err
}

func parseClassification(content string) (bool, error) {
	trimmed := strings.TrimSpace(content)
	trimmed = strings.TrimPrefix(trimmed, "```json")
	trimmed = strings.TrimPrefix(trimmed, "```")
	trimmed = strings.TrimSpace(strings.TrimSuffix(trimmed, "```"))

	var answer struct {
		Risk *bool `json:"risk"`
	}
	if err := json.Unmarshal([]byte(trimmed), &answer); err != nil {
		return false, fmt.Errorf("%w: decode safety classification: %v", ai.ErrInvalidResponse, err)
	}
	if answer.Risk == nil {
		return false, fmt.Errorf("%w: safety classification has no risk field", ai.ErrInvalidResponse)
	}
	return *answer.Risk, nil
}

// WithSafetyClassifier enables the second safety layer.
func (s *Service) WithSafetyClassifier(classifier *SafetyClassifier) *Service {
	s.classifier = classifier
	return s
}

// secondOpinion returns an elevated assessment when the classifier flags a
// message, and false when it does not or when it fails: the filter's verdict
// then stands.
func (s *Service) secondOpinion(ctx context.Context, userID, conversationID, content string) (safety.Assessment, bool) {
	started := time.Now()
	risk, response, err := s.classifier.Classify(ctx, content)
	if s.usage != nil {
		referenceID := conversationID
		event := aiusage.Event{
			UserID:      userID,
			Operation:   aiusage.OperationSafetyClassification,
			Provider:    s.provider,
			Model:       s.classifier.model,
			Latency:     time.Since(started),
			Success:     err == nil,
			ReferenceID: &referenceID,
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
		// Never log the message itself.
		s.log.WarnContext(ctx, "safety classification failed",
			"conversation_id", conversationID,
			"error_category", ai.ErrorCategory(err),
		)
		return safety.Assessment{}, false
	}
	if !risk {
		return safety.Assessment{}, false
	}
	return safety.Assessment{Level: safety.LevelElevated, Category: "severe_distress"}, true
}

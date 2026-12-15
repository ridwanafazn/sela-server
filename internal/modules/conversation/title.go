package conversation

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/platform/aiusage"
	"github.com/ridwanafazn/sela-server/internal/platform/safety"
	"github.com/ridwanafazn/sela-server/prompts"
)

const (
	titleMessages = 4
	titleExcerpt  = 600
	titleMaxRunes = 60
)

// NameConversation gives an unnamed chat a short name once it has a reply. A
// chat that has a name, typed or made, is returned as it is, and so is one the
// model could not name; the app asks again the next time it is opened.
func (s *Service) NameConversation(ctx context.Context, userID, conversationID string) (*ConversationView, error) {
	current, err := s.GetConversation(ctx, userID, conversationID)
	if err != nil || s.llm == nil || (current.Title != nil && strings.TrimSpace(*current.Title) != "") {
		return current, err
	}
	messages, err := s.repo.FirstMessages(ctx, conversationID, titleMessages)
	if err != nil {
		return nil, err
	}
	var talk strings.Builder
	answered := false
	for _, message := range messages {
		answered = answered || message.Role == RoleAssistant
		text := []rune(message.Content)
		if len(text) > titleExcerpt {
			text = text[:titleExcerpt]
		}
		talk.WriteString(message.Role + ": " + string(text) + "\n")
	}
	if !answered {
		return current, nil
	}
	if s.usage != nil {
		if exhausted, err := s.usage.Exhausted(ctx, userID); err == nil && exhausted {
			return current, nil
		}
	}
	language, _, _, err := s.repo.ProfilePreferences(ctx, userID)
	if err != nil {
		return nil, err
	}
	if language != "en" {
		language = "Indonesian"
	} else {
		language = "English"
	}

	started := time.Now()
	response, err := s.llm.Generate(ctx, ai.GenerateRequest{
		Model:           s.model,
		System:          strings.ReplaceAll(prompts.ConversationTitleV1, "{{LANGUAGE}}", language),
		Messages:        []ai.Message{{Role: ai.RoleUser, Content: talk.String()}},
		Temperature:     0.3,
		MaxTokens:       400,
		ReasoningEffort: "low",
		SessionID:       conversationID,
	})
	if s.usage != nil {
		event := aiusage.Event{
			UserID: userID, Operation: aiusage.OperationConversationTitle, Provider: s.provider,
			Model: s.model, Latency: time.Since(started), Success: err == nil, ReferenceID: &conversationID,
		}
		if err == nil {
			event.Model = response.Model
			event.InputTokens, event.OutputTokens = response.Usage.InputTokens, response.Usage.OutputTokens
		} else {
			event.ErrorCategory = ai.ErrorCategory(err)
		}
		s.usage.Record(ctx, event)
	}
	if err != nil {
		s.log.WarnContext(ctx, "conversation naming failed",
			slog.String("conversation_id", conversationID), slog.String("error", err.Error()))
		return current, nil
	}

	title := cleanTitle(response.Content)
	if title == "" || safety.Assess(title).Level != safety.LevelNone {
		return current, nil
	}
	if err := s.repo.NameUnnamedConversation(ctx, userID, conversationID, title); err != nil {
		return nil, err
	}
	view, err := s.GetConversation(ctx, userID, conversationID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, conversationNotFound()
	}
	return view, err
}

// cleanTitle makes the model's answer a list label: lowercase words without
// punctuation, at most four of them. "" when it is not a name.
func cleanTitle(answer string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(answer), "\n")
	words := strings.FieldsFunc(strings.ToLower(line), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && r != '-' && r != '\''
	})
	for index := range words {
		words[index] = strings.Trim(words[index], "-'")
	}
	words = strings.Fields(strings.Join(words, " "))
	if len(words) < 2 {
		return ""
	}
	title := strings.Join(words[:min(len(words), 4)], " ")
	if utf8.RuneCountInString(title) > titleMaxRunes {
		return ""
	}
	return title
}

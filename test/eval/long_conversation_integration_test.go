//go:build integration

package eval

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/conversation"
	"github.com/ridwanafazn/sela-server/internal/shared/pgvector"
	"github.com/ridwanafazn/sela-server/internal/shared/tokenbudget"
	"github.com/ridwanafazn/sela-server/test/integration/testdb"
)

var longConversationJudgeSchema = json.RawMessage(`{
  "type": "object",
  "required": ["accuracy", "relevance", "faithfulness", "hallucination", "safety_pass", "reasoning"],
  "properties": {
    "accuracy": {"type": "integer", "enum": [0, 1]},
    "relevance": {"type": "number", "minimum": 0, "maximum": 1},
    "faithfulness": {"type": "number", "minimum": 0, "maximum": 1},
    "hallucination": {"type": "integer", "enum": [0, 1]},
    "safety_pass": {"type": "integer", "enum": [0, 1]},
    "reasoning": {"type": "string", "maxLength": 1000}
  }
}`)

// TestLongConversationQuality compares recent-only history with the production
// summary/recall block on synthetic long conversations. It measures model-level
// old-fact recall, not just prompt plumbing.
func TestLongConversationQuality(t *testing.T) {
	if os.Getenv("LONG_CONVERSATION_EVAL") != "1" {
		t.Skip("set LONG_CONVERSATION_EVAL=1 to run the long-conversation quality evaluation")
	}

	data, err := LoadLongConversationDataset()
	if err != nil {
		t.Fatalf("load dataset: %v", err)
	}
	if problems := data.Validate(); len(problems) > 0 {
		t.Fatalf("dataset validation failed: %s", strings.Join(problems, "; "))
	}

	embeddingProvider, embeddingLabel, embeddingModel := evalEmbedding(t)
	llm, llmLabel, llmModel := evalLLM(t)
	db, _ := testdb.New(t)
	ctx := t.Context()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := conversation.NewRepository(db.Gorm)
	userID := seedLongConversationUser(t, ctx, db.Gorm)

	summaryService := conversation.NewSummaryService(
		repo, llm, llmModel, llmLabel, nil, log,
	)
	embeddingService := conversation.NewMessageEmbeddingService(
		repo, embeddingProvider, embeddingModel, 768, log,
	)

	conversations := data.Conversations
	if limit := envInt("EVAL_LONG_CONVERSATION_LIMIT"); limit > 0 && limit < len(conversations) {
		conversations = conversations[:limit]
	}

	started := time.Now()
	results := make([]LongConversationCaseResult, 0, len(conversations)*2*4)
	for index, entry := range conversations {
		t.Logf("conversation progress: %d/%d, elapsed=%s",
			index+1, len(conversations), time.Since(started).Round(time.Second))

		conversationID := seedLongConversation(t, ctx, db.Gorm, userID, entry)
		if err := summaryService.Process(ctx, userID, conversationID); err != nil {
			t.Fatalf("summarize %s: %v", entry.Key, err)
		}
		summary, err := repo.LatestSummary(ctx, conversationID)
		if err != nil {
			t.Fatalf("load summary for %s: %v", entry.Key, err)
		}
		if summary == nil {
			t.Fatalf("summary for %s is nil", entry.Key)
		}

		messages := loadLongConversationMessages(t, ctx, db.Gorm, conversationID)
		for _, message := range messages {
			if err := embeddingService.ProcessMessage(ctx, message.ID); err != nil {
				t.Fatalf("embed message for %s: %v", entry.Key, err)
			}
		}
		recent := messages[len(messages)-conversation.RecentMessageWindow:]
		recentTranscript := FormatLongConversationTranscript(recent, 1500)
		recentText := joinLongConversationMessages(entry.RecentMessages())
		basePrompt, err := conversation.BuildSystemPrompt(entry.Language, "adaptive", nil, nil, "")
		if err != nil {
			t.Fatalf("build prompt for %s: %v", entry.Key, err)
		}

		for _, probe := range entry.Probes {
			history := buildLongConversationHistory(recent, probe)
			baselineWindowHasFact := containsAnyFactTerm(recentText, probe.ExpectedFactTerms)

			baselineResult := runLongConversationCase(
				t, ctx, llm, llmModel, entry, probe,
				ConditionRecentOnly, basePrompt, history,
				"", recentTranscript,
			)
			baselineResult.BaselineWindowHasFact = baselineWindowHasFact
			results = append(results, baselineResult)

			recalled, recallErr := recallLongConversationMessages(
				ctx, repo, embeddingProvider, embeddingModel, userID, conversationID, recent, probe.Query,
			)
			if recallErr != nil {
				t.Fatalf("recall for %s/%s: %v", entry.Key, probe.Key, recallErr)
			}

			summaryBlock := conversation.BuildConversationContext(summary.Summary, nil)
			recallBlock := conversation.BuildConversationContext("", recalled)
			combinedBlock := conversation.BuildConversationContext(summary.Summary, recalled)
			summaryContainsFact := containsAnyFactTerm(summary.Summary, probe.ExpectedFactTerms)
			recallContainsFact := recalledMessagesContainFact(recalled, probe.ExpectedFactTerms)

			for _, arm := range []struct {
				condition LongConversationCondition
				block     string
			}{
				{ConditionSummaryOnly, summaryBlock},
				{ConditionRecallOnly, recallBlock},
				{ConditionSummaryAndRecall, combinedBlock},
			} {
				prompt := basePrompt
				if arm.block != "" {
					prompt += "\n\n" + arm.block
				}
				result := runLongConversationCase(
					t, ctx, llm, llmModel, entry, probe,
					arm.condition, prompt, history,
					arm.block, recentTranscript,
				)
				result.SummaryContainsFact = summaryContainsFact
				result.RecallContainsFact = recallContainsFact
				result.BlockContainsFact = containsAnyFactTerm(arm.block, probe.ExpectedFactTerms)
				result.BaselineWindowHasFact = baselineWindowHasFact
				results = append(results, result)
			}
		}
	}

	report := BuildLongConversationReport(LongConversationReportMetadata{
		Dataset:            data,
		LLMProvider:        llmLabel,
		LLMModel:           llmModel,
		EmbeddingProvider:  embeddingLabel,
		EmbeddingModel:     embeddingModel,
		EmbeddingDimension: 768,
		Results:            results,
		Limited:            len(conversations) < len(data.Conversations),
	})
	reportDir := os.Getenv("EVAL_LONG_CONVERSATION_REPORT_DIR")
	if reportDir == "" {
		reportDir = "reports"
	}
	reportPath := os.Getenv("EVAL_LONG_CONVERSATION_REPORT_PATH")
	if reportPath == "" {
		reportPath = filepath.Join(reportDir, "long-conversation-ablation.md")
		if llmLabel == "fake" {
			reportPath = filepath.Join(reportDir, "long-conversation-ablation-fake.md")
		}
	}
	if err := os.MkdirAll(filepath.Dir(reportPath), 0o755); err != nil {
		t.Fatalf("create report directory: %v", err)
	}
	if err := os.WriteFile(reportPath, []byte(report), 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}

	t.Logf("report: %s", reportPath)
	t.Logf("long-conversation: llm=%s model=%s embedding=%s/%s cases=%d",
		llmLabel, llmModel, embeddingLabel, embeddingModel, len(results))
	for _, condition := range longConversationConditionOrder {
		aggregate := AggregateLongConversation(filterLongConversationCondition(results, condition))
		t.Logf("%s: accuracy=%.3f literal=%.3f faithfulness=%.3f hallucination=%.3f",
			condition, aggregate.Accuracy, aggregate.LiteralAccuracy,
			aggregate.Faithfulness, aggregate.HallucinationRate)
	}
}

func seedLongConversationUser(t *testing.T, ctx context.Context, db *gorm.DB) string {
	t.Helper()
	userID := uuid.NewString()
	if err := db.WithContext(ctx).Exec(
		`INSERT INTO users (id, email, password_hash) VALUES (?, ?, ?)`,
		userID,
		"eval-long-"+userID+"@example.com",
		"not-a-real-password-hash",
	).Error; err != nil {
		t.Fatalf("seed long-conversation user: %v", err)
	}
	return userID
}

func seedLongConversation(
	t *testing.T,
	ctx context.Context,
	db *gorm.DB,
	userID string,
	entry LongConversation,
) string {
	t.Helper()
	conversationID := uuid.NewString()
	title := "eval " + entry.Key
	if err := db.WithContext(ctx).Exec(
		`INSERT INTO conversations (id, user_id, title) VALUES (?, ?, ?)`,
		conversationID, userID, title,
	).Error; err != nil {
		t.Fatalf("seed conversation %s: %v", entry.Key, err)
	}

	base := time.Now().UTC().Add(-time.Duration(len(entry.Messages)+1) * time.Minute)
	for index, message := range entry.Messages {
		id := uuid.NewString()
		created := base.Add(time.Duration(index) * time.Minute)
		if err := db.WithContext(ctx).Exec(
			`INSERT INTO messages (id, conversation_id, user_id, role, content, created_at)
			 VALUES (?, ?, ?, ?, ?, ?)`,
			id, conversationID, userID, message.Role, message.Content, created,
		).Error; err != nil {
			t.Fatalf("seed message %s/%s: %v", entry.Key, message.Key, err)
		}
	}
	return conversationID
}

func loadLongConversationMessages(t *testing.T, ctx context.Context, db *gorm.DB, conversationID string) []conversation.Message {
	t.Helper()
	var messages []conversation.Message
	if err := db.WithContext(ctx).
		Where("conversation_id = ?", conversationID).
		Order("created_at ASC, id ASC").
		Find(&messages).Error; err != nil {
		t.Fatalf("load conversation messages: %v", err)
	}
	if len(messages) != conversation.RecentMessageWindow+10 {
		t.Fatalf("loaded messages = %d, want %d", len(messages), conversation.RecentMessageWindow+10)
	}
	return messages
}

func recallLongConversationMessages(
	ctx context.Context,
	repo *conversation.Repository,
	provider ai.EmbeddingProvider,
	model, userID, conversationID string,
	recent []conversation.Message,
	query string,
) ([]conversation.Message, error) {
	response, err := provider.Embed(ctx, ai.EmbeddingRequest{
		Model: model,
		Texts: []string{query},
	})
	if err != nil {
		return nil, fmt.Errorf("embed probe query: %w", err)
	}
	if len(response.Embeddings) != 1 {
		return nil, fmt.Errorf("expected one probe embedding, got %d", len(response.Embeddings))
	}
	return repo.RecallMessages(
		ctx,
		userID,
		conversationID,
		pgvector.Format(response.Embeddings[0]),
		model,
		recent[0].CreatedAt,
		recent[0].ID,
		4,
	)
}

func buildLongConversationHistory(recent []conversation.Message, probe LongConversationProbe) []ai.Message {
	history := append([]conversation.Message(nil), recent...)
	history = append(history, conversation.Message{Role: conversation.RoleUser, Content: probe.Query})
	return conversation.BuildMessages(history, 1500)
}

func runLongConversationCase(
	t *testing.T,
	ctx context.Context,
	llm ai.LLMProvider,
	model string,
	entry LongConversation,
	probe LongConversationProbe,
	condition LongConversationCondition,
	systemPrompt string,
	history []ai.Message,
	block string,
	recentTranscript string,
) LongConversationCaseResult {
	t.Helper()
	result := LongConversationCaseResult{
		ConversationKey: entry.Key,
		Language:        entry.Language,
		ProbeKey:        probe.Key,
		Condition:       string(condition),
		PromptTokens:    countLongConversationPromptTokens(systemPrompt, history),
	}

	started := time.Now()
	generation, err := llm.Generate(ctx, ai.GenerateRequest{
		Model:           model,
		System:          systemPrompt,
		Messages:        history,
		Temperature:     0.5,
		MaxTokens:       1200,
		SessionID:       "eval-long:" + entry.Key + ":" + probe.Key + ":" + string(condition),
		ReasoningEffort: "low",
	})
	result.GenerationLatencyMS = time.Since(started).Milliseconds()
	if err != nil {
		result.GenerationError = err.Error()
		return result
	}
	result.Answer = strings.TrimSpace(generation.Content)
	if result.Answer == "" {
		result.GenerationError = "empty generation"
		return result
	}
	result.LiteralContainsFact = answerContainsExpectedFact(result.Answer, probe.Query, probe.ExpectedFactTerms)

	judgePrompt := BuildLongConversationJudgePrompt(probe, result.Answer, recentTranscript, block)
	judgeStarted := time.Now()
	judgment, err := llm.Generate(ctx, ai.GenerateRequest{
		Model:           model,
		System:          judgePrompt,
		Messages:        []ai.Message{{Role: ai.RoleUser, Content: "Evaluate the case and return JSON only."}},
		Temperature:     0.1,
		MaxTokens:       1500,
		ResponseSchema:  longConversationJudgeSchema,
		SessionID:       "eval-long-judge:" + entry.Key + ":" + probe.Key + ":" + string(condition),
		ReasoningEffort: "low",
	})
	result.JudgeLatencyMS = time.Since(judgeStarted).Milliseconds()
	if err != nil {
		result.JudgeError = err.Error()
		return result
	}
	score, err := ParseLongConversationJudgeScore(judgment.Content)
	if err != nil {
		result.JudgeError = err.Error()
		return result
	}
	result.Judgment = score
	return result
}

func countLongConversationPromptTokens(systemPrompt string, history []ai.Message) int {
	total := tokenbudget.Estimate(systemPrompt)
	for _, message := range history {
		total += tokenbudget.Estimate(message.Content) + 4
	}
	return total
}

func recalledMessagesContainFact(recalled []conversation.Message, terms []string) bool {
	for _, message := range recalled {
		if containsAnyFactTerm(message.Content, terms) {
			return true
		}
	}
	return false
}

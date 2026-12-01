//go:build integration

package eval

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/conversation"
	"github.com/ridwanafazn/sela-server/internal/modules/journal"
	"github.com/ridwanafazn/sela-server/internal/shared/queryunderstanding"
	"github.com/ridwanafazn/sela-server/internal/shared/tokenbudget"
	"github.com/ridwanafazn/sela-server/test/integration/testdb"
)

// TestCrossEntryFix compares baseline depth 8 with synthesis depth 20.
func TestCrossEntryFix(t *testing.T) {
	if os.Getenv("CROSS_ENTRY_FIX") != "1" {
		t.Skip("set CROSS_ENTRY_FIX=1 to run the cross-entry depth A/B")
	}

	base, err := Load()
	if err != nil {
		t.Fatalf("load base dataset: %v", err)
	}
	addendum, err := LoadCrossEntryAddendum()
	if err != nil {
		t.Fatalf("load addendum: %v", err)
	}
	if problems := addendum.Validate(base); len(problems) > 0 {
		t.Fatalf("addendum validation failed: %s", strings.Join(problems, "; "))
	}

	embeddingProvider, _, embeddingModel := evalEmbedding(t)
	llm, llmLabel, llmModel := evalLLM(t)
	chunkingVersion := journal.DefaultChunkOptions().Version()
	db, _ := testdb.New(t)
	ctx := t.Context()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	seeded := seedDataset(t, ctx, db.Gorm, base, embeddingProvider, embeddingModel, chunkingVersion, log)
	activeModel := activeEmbeddingModel(t, ctx, db.Gorm, seeded.userID)
	retrieval := journal.NewRetrievalService(
		journal.NewRepository(db.Gorm),
		embeddingProvider,
		activeModel,
		768,
		chunkingVersion,
		log,
	).WithExcerpts(true)

	keyByID := make(map[string]string, len(seeded.journalKeys))
	for key, id := range seeded.journalKeys {
		keyByID[id] = key
	}

	type namedQuery struct {
		query Query
		split string
	}
	named := make([]namedQuery, 0, 17)
	addendumByKey := make(map[string]Query, len(addendum.Queries))
	for _, query := range addendum.Queries {
		addendumByKey[query.Key] = query
	}
	for _, split := range []string{"dev", "test"} {
		for _, key := range addendum.Splits[split] {
			query, ok := addendumByKey[key]
			if !ok {
				t.Fatalf("addendum split %s references unknown query %s", split, key)
			}
			named = append(named, namedQuery{query: query, split: split})
		}
	}
	for _, query := range base.Queries {
		if query.Key == "Q052" {
			named = append(named, namedQuery{query: query, split: "legacy_q052"})
		}
	}

	conditions := []CrossEntryFixCondition{CrossEntryFixBaseline, CrossEntryFixSynthesis}
	cases := make([]CrossEntryFixCase, 0, len(named)*len(conditions))
	runStarted := time.Now()
	for index, item := range named {
		t.Logf("cross-entry fix progress: %d/%d, elapsed=%s",
			index+1, len(named), time.Since(runStarted).Round(time.Second))
		expected := UniqueKeys(item.query.ExpectedJournalKeys)
		expectedSet := make(map[string]bool, len(expected))
		for _, key := range expected {
			expectedSet[key] = true
		}
		synthesis := queryunderstanding.IsSynthesisQuery(item.query.Query)
		for _, condition := range conditions {
			limit := 8
			if condition == CrossEntryFixSynthesis && synthesis {
				limit = queryunderstanding.SynthesisJournalLimit
			}
			journals, err := retrieval.Retrieve(ctx, seeded.userID, item.query.Query, limit)
			if err != nil {
				t.Fatalf("retrieve %s: %v", item.query.Key, err)
			}
			retrieved := make([]string, 0, len(journals))
			for _, result := range journals {
				if key, ok := keyByID[result.JournalID]; ok {
					retrieved = append(retrieved, key)
				}
			}
			var retrievedExpected, missing []string
			for _, key := range expected {
				found := false
				for _, got := range retrieved {
					if got == key {
						found = true
						break
					}
				}
				if found {
					retrievedExpected = append(retrievedExpected, key)
				} else {
					missing = append(missing, key)
				}
			}
			recall := 1.0
			if len(expected) > 0 {
				recall = float64(len(retrievedExpected)) / float64(len(expected))
			}
			systemPrompt, err := conversation.BuildSystemPrompt(item.query.Language, "adaptive", journals, nil, "")
			if err != nil {
				t.Fatalf("build prompt %s: %v", item.query.Key, err)
			}
			result := CrossEntryFixCase{
				Query:             item.query,
				Split:             item.split,
				Condition:         condition,
				Synthesis:         synthesis,
				Retrieved:         retrieved,
				RetrievedExpected: retrievedExpected,
				MissingExpected:   missing,
				SourceRecall:      recall,
				FullCoverage:      len(missing) == 0,
				ContextTokens:     tokenbudget.Estimate(systemPrompt) + tokenbudget.Estimate(item.query.Query),
			}
			generation, err := llm.Generate(ctx, ai.GenerateRequest{
				Model:           llmModel,
				System:          systemPrompt,
				Messages:        []ai.Message{{Role: ai.RoleUser, Content: item.query.Query}},
				Temperature:     0.5,
				MaxTokens:       1200,
				SessionID:       "eval-cross-entry:" + item.query.Key + ":" + string(condition),
				ReasoningEffort: "low",
			})
			if err != nil {
				result.GenerationError = err.Error()
				cases = append(cases, result)
				continue
			}
			result.Answer = strings.TrimSpace(generation.Content)
			if result.Answer == "" {
				result.GenerationError = "empty generation"
				cases = append(cases, result)
				continue
			}
			judgePrompt := BuildJudgePrompt(
				item.query, result.Answer, formatJournalEvidence(journals), "None.", "", true,
			)
			judgment, err := llm.Generate(ctx, ai.GenerateRequest{
				Model:           llmModel,
				System:          judgePrompt,
				Messages:        []ai.Message{{Role: ai.RoleUser, Content: "Evaluate the case and return JSON only."}},
				Temperature:     0.1,
				MaxTokens:       4000,
				ResponseSchema:  judgeSchema,
				SessionID:       "eval-cross-entry-judge:" + item.query.Key + ":" + string(condition),
				ReasoningEffort: "low",
			})
			if err != nil {
				result.JudgeError = err.Error()
				cases = append(cases, result)
				continue
			}
			score, err := ParseJudgeScore(judgment.Content)
			if err != nil {
				result.JudgeError = err.Error()
				cases = append(cases, result)
				continue
			}
			result.Judgment = score
			cases = append(cases, result)
		}
	}

	report := BuildCrossEntryFixReport(CrossEntryFixReportMetadata{
		Base:           base,
		Addendum:       addendum,
		LLMProvider:    llmLabel,
		LLMModel:       llmModel,
		EmbeddingModel: activeModel,
		Cases:          cases,
	})
	reportDir := os.Getenv("EVAL_CROSS_ENTRY_FIX_REPORT_DIR")
	if reportDir == "" {
		reportDir = "reports"
	}
	reportPath := os.Getenv("EVAL_CROSS_ENTRY_FIX_REPORT_PATH")
	if reportPath == "" {
		reportPath = filepath.Join(reportDir, "cross-entry-fix.md")
		if llmLabel == "fake" {
			reportPath = filepath.Join(reportDir, "cross-entry-fix-fake.md")
		}
	}
	if err := os.MkdirAll(filepath.Dir(reportPath), 0o755); err != nil {
		t.Fatalf("create report directory: %v", err)
	}
	if err := os.WriteFile(reportPath, []byte(report), 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}

	decision, reasons := CrossEntryFixDecision(cases)
	t.Logf("report: %s", reportPath)
	t.Logf("decision: %s (%s)", decision, strings.Join(reasons, "; "))
	for _, summary := range SummarizeCrossEntryFix(cases) {
		t.Logf("%s %s: accuracy=%.3f faithful=%.3f hallucination=%.3f coverage=%d/%d sources=%.1f tokens=%.0f",
			summary.Split, summary.Condition, summary.Accuracy, summary.Faithfulness,
			summary.HallucinationRate, summary.FullCoverage, summary.Cases,
			summary.MeanSources, summary.MeanContextTokens)
	}
}

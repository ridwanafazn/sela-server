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

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/journal"
	"github.com/ridwanafazn/sela-server/internal/shared/prompttext"
	"github.com/ridwanafazn/sela-server/test/integration/testdb"
)

type rerankerCase struct {
	Query    Query
	Baseline []string
	Reranked []string
	Latency  time.Duration
	Error    string
}

func TestRerankerExperiment(t *testing.T) {
	if os.Getenv("RERANKER_EXPERIMENT") != "1" {
		t.Skip("set RERANKER_EXPERIMENT=1 to run the reranker experiment")
	}

	data, err := Load()
	if err != nil {
		t.Fatalf("load dataset: %v", err)
	}
	provider, _, configuredModel := evalEmbedding(t)
	llm, llmLabel, llmModel := evalLLM(t)
	chunkingVersion := journal.DefaultChunkOptions().Version()
	db, _ := testdb.New(t)
	ctx := t.Context()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	seeded := seedDataset(t, ctx, db.Gorm, data, provider, configuredModel, chunkingVersion, log)
	activeModel := activeEmbeddingModel(t, ctx, db.Gorm, seeded.userID)
	retrieval := journal.NewRetrievalService(
		journal.NewRepository(db.Gorm),
		provider,
		activeModel,
		768,
		chunkingVersion,
		log,
	)

	queries := make([]Query, 0, 10)
	for _, query := range data.Queries {
		if len(query.ExpectedJournalKeys) == 0 {
			continue
		}
		queries = append(queries, query)
		if len(queries) == 10 {
			break
		}
	}

	cases := make([]rerankerCase, 0, len(queries))
	for _, query := range queries {
		retrieved, err := retrieval.Retrieve(ctx, seeded.userID, query.Query, 12)
		if err != nil {
			t.Fatalf("retrieve %s: %v", query.Key, err)
		}
		if len(retrieved) < 2 {
			continue
		}
		baselineKeys := retrievedKeys(retrieved, seeded.journalKeys)
		started := time.Now()
		reranked, rerankErr := rerankWithLLM(ctx, llm, llmModel, query.Query, retrieved)
		latency := time.Since(started)
		result := rerankerCase{Query: query, Baseline: baselineKeys, Latency: latency}
		if rerankErr != nil {
			result.Error = rerankErr.Error()
			result.Reranked = baselineKeys
			cases = append(cases, result)
			continue
		}
		rerankedKeys := retrievedKeys(reranked, seeded.journalKeys)
		result.Reranked = rerankedKeys
		cases = append(cases, result)
	}

	report, decision := buildRerankerReport(llmLabel, llmModel, cases)
	reportPath := filepath.Join("reports", "reranker-experiment.md")
	if err := os.MkdirAll(filepath.Dir(reportPath), 0o755); err != nil {
		t.Fatalf("create report directory: %v", err)
	}
	if err := os.WriteFile(reportPath, []byte(report), 0o644); err != nil {
		t.Fatalf("write reranker report: %v", err)
	}
	t.Logf("report: %s", reportPath)
	t.Logf("decision: %s", decision)
}

func rerankWithLLM(
	ctx context.Context,
	llm ai.LLMProvider,
	model, query string,
	candidates []journal.RetrievedJournal,
) ([]journal.RetrievedJournal, error) {
	var builder strings.Builder
	fmt.Fprintf(&builder, "Rerank the journal candidates for the query. Return a JSON array of candidate IDs, most relevant first. Use only IDs from the list. If none are relevant, return [].\n\n")
	fmt.Fprintf(&builder, "Query: %s\n\nCandidates:\n", query)
	for _, entry := range candidates {
		title := ""
		if entry.Title != nil {
			title = *entry.Title
		}
		fmt.Fprintf(&builder, "- id=%s date=%s title=%q excerpt=%s\n",
			entry.JournalID,
			entry.EntryDate.Format("2006-01-02"),
			prompttext.Escape(title),
			prompttext.Escape(entry.Excerpt),
		)
	}

	response, err := llm.Generate(ctx, ai.GenerateRequest{
		Model:       model,
		System:      builder.String(),
		Messages:    []ai.Message{{Role: ai.RoleUser, Content: "Return the JSON array only."}},
		Temperature: 0.1,
		MaxTokens:   600,
		SessionID:   "eval-reranker:" + query,
	})
	if err != nil {
		return nil, err
	}
	content := strings.TrimSpace(response.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var ids []string
	if err := json.Unmarshal([]byte(content), &ids); err != nil {
		return nil, fmt.Errorf("decode reranker response: %w", err)
	}
	byID := make(map[string]journal.RetrievedJournal, len(candidates))
	for _, entry := range candidates {
		byID[entry.JournalID] = entry
	}
	ordered := make([]journal.RetrievedJournal, 0, len(candidates))
	seen := make(map[string]bool, len(candidates))
	for _, id := range ids {
		entry, ok := byID[id]
		if !ok || seen[id] {
			continue
		}
		seen[id] = true
		ordered = append(ordered, entry)
	}
	for _, entry := range candidates {
		if !seen[entry.JournalID] {
			ordered = append(ordered, entry)
		}
	}
	return ordered, nil
}

func retrievedKeys(entries []journal.RetrievedJournal, journalKeys map[string]string) []string {
	keys := make([]string, 0, len(entries))
	for _, entry := range entries {
		if key, ok := journalKeyByID(journalKeys, entry.JournalID); ok {
			keys = append(keys, key)
		}
	}
	return keys
}

func buildRerankerReport(provider, model string, cases []rerankerCase) (string, string) {
	baselineCases := make([]RetrievalCaseResult, 0, len(cases))
	rerankedCases := make([]RetrievalCaseResult, 0, len(cases))
	var totalLatency time.Duration
	var errors int
	for _, item := range cases {
		baselineCases = append(baselineCases, RetrievalCaseResult{Query: item.Query, Retrieved: item.Baseline})
		rerankedCases = append(rerankedCases, RetrievalCaseResult{Query: item.Query, Retrieved: item.Reranked})
		totalLatency += item.Latency
		if item.Error != "" {
			errors++
		}
	}
	baseline := AggregateResults(baselineCases, ExpectedJournalKeys)
	reranked := AggregateResults(rerankedCases, ExpectedJournalKeys)
	averageLatency := time.Duration(0)
	if len(cases) > 0 {
		averageLatency = totalLatency / time.Duration(len(cases))
	}

	decision := "reject"
	if reranked.NDCGAt8 > baseline.NDCGAt8+0.01 && averageLatency < 1500*time.Millisecond {
		decision = "adopt"
	}

	var builder strings.Builder
	fmt.Fprintf(&builder, "# Reranker Experiment\n\n")
	fmt.Fprintf(&builder, "Generated: %s\n\n", time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&builder, "- Provider: `%s`\n", provider)
	fmt.Fprintf(&builder, "- Model: `%s`\n", model)
	fmt.Fprintf(&builder, "- Queries: %d\n", len(cases))
	fmt.Fprintf(&builder, "- Reranker errors: %d\n", errors)
	fmt.Fprintf(&builder, "- Average reranker latency: %s\n\n", averageLatency.Round(time.Millisecond))
	fmt.Fprintf(&builder, "| Arm | Recall@5 | Recall@8 | MRR@10 | nDCG@8 |\n")
	fmt.Fprintf(&builder, "|---|---:|---:|---:|---:|\n")
	fmt.Fprintf(&builder, "| Weighted retrieval | %.3f | %.3f | %.3f | %.3f |\n",
		baseline.RecallAt5, baseline.RecallAt8, baseline.MRRAt10, baseline.NDCGAt8)
	fmt.Fprintf(&builder, "| LLM reranker | %.3f | %.3f | %.3f | %.3f |\n\n",
		reranked.RecallAt5, reranked.RecallAt8, reranked.MRRAt10, reranked.NDCGAt8)
	fmt.Fprintf(&builder, "## Decision\n\n")
	if decision == "adopt" {
		fmt.Fprintf(&builder, "Adopt: nDCG@8 improves by more than 0.01 with acceptable latency.\n")
	} else {
		fmt.Fprintf(&builder, "Reject for now: no material nDCG@8 gain or latency exceeds the 1.5s budget. Keep the weighted retrieval path.\n")
	}
	return builder.String(), decision
}

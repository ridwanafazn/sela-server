//go:build integration

package eval

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ridwanafazn/sela-server/internal/modules/journal"
	"github.com/ridwanafazn/sela-server/internal/shared/queryunderstanding"
	"github.com/ridwanafazn/sela-server/test/integration/testdb"
)

func TestAmbiguousFollowUpAblation(t *testing.T) {
	if os.Getenv("AMBIGUOUS_ABLATION") != "1" {
		t.Skip("set AMBIGUOUS_ABLATION=1 to run the ambiguous follow-up ablation")
	}

	data, err := Load()
	if err != nil {
		t.Fatalf("load dataset: %v", err)
	}
	provider, providerLabel, configuredModel := evalEmbedding(t)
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

	ambiguousQueries := []string{
		"kalau itu gimana?",
		"what about that?",
		"yang tadi bagaimana?",
		"how about that?",
		"itu gimana?",
	}
	previous := make([]Query, 0, len(ambiguousQueries))
	for _, query := range data.Queries {
		if len(query.ExpectedJournalKeys) == 0 {
			continue
		}
		previous = append(previous, query)
		if len(previous) == len(ambiguousQueries) {
			break
		}
	}

	var baselineRecall, resolvedRecall float64
	for index, query := range previous {
		ambiguous := ambiguousQueries[index]
		resolved := queryunderstanding.Resolve(ambiguous, query.Query)
		baselineKeys, err := retrieveKeys(ctx, retrieval, seeded, ambiguous)
		if err != nil {
			t.Fatalf("baseline retrieve: %v", err)
		}
		resolvedKeys, err := retrieveKeys(ctx, retrieval, seeded, resolved)
		if err != nil {
			t.Fatalf("resolved retrieve: %v", err)
		}
		baselineRecall += recallAtK(baselineKeys, UniqueKeys(query.ExpectedJournalKeys), 8)
		resolvedRecall += recallAtK(resolvedKeys, UniqueKeys(query.ExpectedJournalKeys), 8)
	}
	baselineRecall /= float64(len(previous))
	resolvedRecall /= float64(len(previous))

	report := buildAmbiguousReport(providerLabel, activeModel, len(previous), baselineRecall, resolvedRecall)
	reportPath := filepath.Join("reports", "ambiguous-ablation.md")
	if err := os.MkdirAll(filepath.Dir(reportPath), 0o755); err != nil {
		t.Fatalf("create report directory: %v", err)
	}
	if err := os.WriteFile(reportPath, []byte(report), 0o644); err != nil {
		t.Fatalf("write ambiguous report: %v", err)
	}
	t.Logf("report: %s", reportPath)
	t.Logf("ambiguous follow-up Recall@8: baseline=%.3f resolved=%.3f", baselineRecall, resolvedRecall)
}

func retrieveKeys(
	ctx context.Context,
	retrieval *journal.RetrievalService,
	seeded seededDataset,
	query string,
) ([]string, error) {
	results, err := retrieval.Retrieve(ctx, seeded.userID, query, 8)
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(results))
	for _, entry := range results {
		if key, ok := journalKeyByID(seeded.journalKeys, entry.JournalID); ok {
			keys = append(keys, key)
		}
	}
	return keys, nil
}

func buildAmbiguousReport(provider, model string, cases int, baseline, resolved float64) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "# Ambiguous Follow-Up Ablation\n\n")
	fmt.Fprintf(&builder, "Generated: %s\n\n", time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&builder, "- Embedding provider: `%s`\n", provider)
	fmt.Fprintf(&builder, "- Embedding model: `%s`\n", model)
	fmt.Fprintf(&builder, "- Cases: %d\n\n", cases)
	fmt.Fprintf(&builder, "| Arm | Recall@8 |\n")
	fmt.Fprintf(&builder, "|---|---:|\n")
	fmt.Fprintf(&builder, "| Ambiguous query alone | %.3f |\n", baseline)
	fmt.Fprintf(&builder, "| Resolved with previous user message | %.3f |\n\n", resolved)
	fmt.Fprintf(&builder, "Resolution prepends the previous user message only when the query is short or pronoun-heavy. ")
	fmt.Fprintf(&builder, "It is deterministic and does not use an LLM.\n")
	return builder.String()
}

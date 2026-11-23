//go:build integration

package eval

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ridwanafazn/sela-server/internal/modules/journal"
	"github.com/ridwanafazn/sela-server/test/integration/testdb"
)

type prefixResult struct {
	Label   string
	Metrics Aggregate
}

func TestEmbeddingPrefixAblation(t *testing.T) {
	if os.Getenv("PREFIX_ABLATION") != "1" {
		t.Skip("set PREFIX_ABLATION=1 to run the embedding prefix ablation")
	}

	data, err := Load()
	if err != nil {
		t.Fatalf("load dataset: %v", err)
	}
	if problems := data.Validate(); len(problems) > 0 {
		t.Fatalf("dataset validation failed: %s", strings.Join(problems, "; "))
	}

	results := make([]prefixResult, 0, 2)
	for _, arm := range []struct {
		label          string
		documentPrefix string
		queryPrefix    string
	}{
		{label: "raw", documentPrefix: "", queryPrefix: ""},
		{label: "nomic task prefixes", documentPrefix: "search_document: ", queryPrefix: "search_query: "},
	} {
		t.Run(arm.label, func(t *testing.T) {
			provider, _, configuredModel := evalEmbedding(t)
			chunkingVersion := journal.DefaultChunkOptions().Version()
			db, _ := testdb.New(t)
			ctx := t.Context()
			log := slog.New(slog.NewTextHandler(io.Discard, nil))
			seeded := seedDataset(t, ctx, db.Gorm, data, provider, configuredModel, chunkingVersion, log)
			activeModel := activeEmbeddingModel(t, ctx, db.Gorm, seeded.userID)

			if arm.documentPrefix != "" {
				embeddingService := journal.NewEmbeddingService(
					journal.NewRepository(db.Gorm),
					provider,
					activeModel,
					"eval",
					768,
					nil,
					log,
				).WithDocumentPrefix(arm.documentPrefix)
				for _, entry := range data.Journals {
					if err := embeddingService.ProcessJournal(ctx, seeded.journalKeys[entry.Key]); err != nil {
						t.Fatalf("re-embed %s: %v", entry.Key, err)
					}
				}
			}

			retrieval := journal.NewRetrievalService(
				journal.NewRepository(db.Gorm),
				provider,
				activeModel,
				768,
				chunkingVersion,
				log,
			).WithQueryPrefix(arm.queryPrefix)
			results = append(results, prefixResult{
				Label:   arm.label,
				Metrics: evaluateFusionMode(t, ctx, retrieval, seeded, data),
			})
		})
	}

	report := buildPrefixReport(results)
	reportPath := filepath.Join("reports", "prefix-ablation.md")
	if err := os.MkdirAll(filepath.Dir(reportPath), 0o755); err != nil {
		t.Fatalf("create report directory: %v", err)
	}
	if err := os.WriteFile(reportPath, []byte(report), 0o644); err != nil {
		t.Fatalf("write prefix report: %v", err)
	}
	t.Logf("report: %s", reportPath)
	for _, result := range results {
		t.Logf("%s: Recall@5=%.3f Recall@8=%.3f MRR@10=%.3f nDCG@8=%.3f",
			result.Label,
			result.Metrics.RecallAt5,
			result.Metrics.RecallAt8,
			result.Metrics.MRRAt10,
			result.Metrics.NDCGAt8,
		)
	}
}

func buildPrefixReport(results []prefixResult) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "# Embedding Prefix Ablation\n\n")
	fmt.Fprintf(&builder, "Generated: %s\n\n", time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&builder, "- Embedding model: `nomic-embed-text`\n")
	fmt.Fprintf(&builder, "- Dataset: v1 (100 queries)\n\n")
	fmt.Fprintf(&builder, "| Arm | Recall@5 | Recall@8 | MRR@10 | nDCG@8 | Context P@8 | Context R@8 |\n")
	fmt.Fprintf(&builder, "|---|---:|---:|---:|---:|---:|---:|\n")
	for _, result := range results {
		fmt.Fprintf(&builder, "| %s | %.3f | %.3f | %.3f | %.3f | %.3f | %.3f |\n",
			result.Label,
			result.Metrics.RecallAt5,
			result.Metrics.RecallAt8,
			result.Metrics.MRRAt10,
			result.Metrics.NDCGAt8,
			result.Metrics.ContextPrecisionAt8,
			result.Metrics.ContextRecallAt8,
		)
	}
	fmt.Fprintf(&builder, "\nTask prefixes require a full re-embed when adopted. They are accepted only when the gain is material and consistent.\n\n")
	decision := "reject"
	if len(results) == 2 && results[1].Metrics.RecallAt8 > results[0].Metrics.RecallAt8 &&
		results[1].Metrics.NDCGAt8 >= results[0].Metrics.NDCGAt8 {
		decision = "adopt"
	}
	fmt.Fprintf(&builder, "Final decision: **%s**.\n", decision)
	return builder.String()
}

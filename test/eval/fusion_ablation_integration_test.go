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
	"github.com/ridwanafazn/sela-server/test/integration/testdb"
)

type fusionResult struct {
	Mode    journal.FusionMode
	Metrics Aggregate
}

func TestFusionAblation(t *testing.T) {
	if os.Getenv("FUSION_ABLATION") != "1" {
		t.Skip("set FUSION_ABLATION=1 to run the fusion ablation")
	}

	data, err := Load()
	if err != nil {
		t.Fatalf("load dataset: %v", err)
	}
	if problems := data.Validate(); len(problems) > 0 {
		t.Fatalf("dataset validation failed: %s", strings.Join(problems, "; "))
	}

	provider, providerLabel, configuredModel := evalEmbedding(t)
	chunkingVersion := journal.DefaultChunkOptions().Version()
	db, _ := testdb.New(t)
	ctx := t.Context()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	seeded := seedDataset(t, ctx, db.Gorm, data, provider, configuredModel, chunkingVersion, log)
	activeModel := activeEmbeddingModel(t, ctx, db.Gorm, seeded.userID)

	results := make([]fusionResult, 0, 2)
	for _, mode := range []journal.FusionMode{journal.FusionWeighted, journal.FusionRRF} {
		retrieval := journal.NewRetrievalService(
			journal.NewRepository(db.Gorm),
			provider,
			activeModel,
			768,
			chunkingVersion,
			log,
		).WithFusion(mode)
		results = append(results, fusionResult{
			Mode:    mode,
			Metrics: evaluateFusionMode(t, ctx, retrieval, seeded, data),
		})
	}

	report := buildFusionReport(providerLabel, activeModel, results)
	reportPath := filepath.Join("reports", "fusion-ablation.md")
	if err := os.MkdirAll(filepath.Dir(reportPath), 0o755); err != nil {
		t.Fatalf("create report directory: %v", err)
	}
	if err := os.WriteFile(reportPath, []byte(report), 0o644); err != nil {
		t.Fatalf("write fusion report: %v", err)
	}
	t.Logf("report: %s", reportPath)
	for _, result := range results {
		t.Logf("%s: Recall@5=%.3f Recall@8=%.3f MRR@10=%.3f nDCG@8=%.3f",
			result.Mode,
			result.Metrics.RecallAt5,
			result.Metrics.RecallAt8,
			result.Metrics.MRRAt10,
			result.Metrics.NDCGAt8,
		)
	}
}

func evaluateFusionMode(
	t *testing.T,
	ctx context.Context,
	retrieval *journal.RetrievalService,
	seeded seededDataset,
	data Dataset,
) Aggregate {
	t.Helper()

	cases := make([]RetrievalCaseResult, 0, len(data.Queries))
	for _, query := range data.Queries {
		started := time.Now()
		retrieved, err := retrieval.Retrieve(ctx, seeded.userID, query.Query, 10)
		latency := time.Since(started)
		if err != nil {
			t.Fatalf("retrieve %s: %v", query.Key, err)
		}
		keys := make([]string, 0, len(retrieved))
		for _, entry := range retrieved {
			if key, ok := journalKeyByID(seeded.journalKeys, entry.JournalID); ok {
				keys = append(keys, key)
			}
		}
		cases = append(cases, RetrievalCaseResult{Query: query, Retrieved: keys, Latency: latency})
	}
	return AggregateResults(cases, ExpectedJournalKeys)
}

func buildFusionReport(provider, model string, results []fusionResult) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "# Fusion Ablation\n\n")
	fmt.Fprintf(&builder, "Generated: %s\n\n", time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&builder, "- Embedding provider: `%s`\n", provider)
	fmt.Fprintf(&builder, "- Embedding model: `%s`\n", model)
	fmt.Fprintf(&builder, "- Dataset: v1 (100 queries)\n\n")
	fmt.Fprintf(&builder, "| Fusion | Recall@5 | Recall@8 | MRR@10 | nDCG@8 | Context P@8 | Context R@8 | p95 latency |\n")
	fmt.Fprintf(&builder, "|---|---:|---:|---:|---:|---:|---:|---:|\n")
	for _, result := range results {
		fmt.Fprintf(&builder, "| %s | %.3f | %.3f | %.3f | %.3f | %.3f | %.3f | %s |\n",
			result.Mode,
			result.Metrics.RecallAt5,
			result.Metrics.RecallAt8,
			result.Metrics.MRRAt10,
			result.Metrics.NDCGAt8,
			result.Metrics.ContextPrecisionAt8,
			result.Metrics.ContextRecallAt8,
			result.Metrics.P95Latency.Round(time.Millisecond),
		)
	}
	fmt.Fprintf(&builder, "\nRRF uses `1 / (60 + rank)` over the full-text and vector channels. ")
	fmt.Fprintf(&builder, "Weighted fusion uses the production score.\n\n")
	decision := "keep weighted"
	if len(results) == 2 && results[1].Metrics.RecallAt8 > results[0].Metrics.RecallAt8+0.02 &&
		results[1].Metrics.NDCGAt8 >= results[0].Metrics.NDCGAt8 {
		decision = "adopt RRF"
	}
	fmt.Fprintf(&builder, "Final decision: **%s**.\n", decision)
	return builder.String()
}

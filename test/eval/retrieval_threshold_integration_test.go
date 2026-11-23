//go:build integration

package eval

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ridwanafazn/sela-server/internal/modules/journal"
	"github.com/ridwanafazn/sela-server/test/integration/testdb"
)

type observedEntry struct {
	Key         string
	HybridScore float64
	VectorScore float64
}

type observedQuery struct {
	Query   Query
	Entries []observedEntry
	Latency time.Duration
}

type thresholdResult struct {
	Threshold            float64
	RecallAt8            float64
	EmptyRate            float64
	UnanswerableFalsePos float64
}

type scoreSeparation struct {
	AnswerableTopHybridP50   float64
	UnanswerableTopHybridP50 float64
	AnswerableTopVectorP50   float64
	UnanswerableTopVectorP50 float64
	AnswerableTopVectorMax   float64
	UnanswerableTopVectorMin float64
}

func TestRetrievalThresholdSweep(t *testing.T) {
	if os.Getenv("RETRIEVAL_THRESHOLD_SWEEP") != "1" {
		t.Skip("set RETRIEVAL_THRESHOLD_SWEEP=1 to run the threshold sweep")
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
	retrieval := journal.NewRetrievalService(
		journal.NewRepository(db.Gorm),
		provider,
		activeModel,
		768,
		chunkingVersion,
		log,
	).WithMinScore(0).WithMinVectorScore(0)

	observed := observeUngated(t, ctx, retrieval, seeded, data)
	hybridThresholds := []float64{0.25, 0.30, 0.35, 0.40, 0.45, 0.50, 0.55}
	vectorThresholds := []float64{0.20, 0.25, 0.30, 0.35, 0.40, 0.45, 0.50, 0.55, 0.60, 0.65, 0.70}

	hybridResults := make([]thresholdResult, 0, len(hybridThresholds))
	for _, threshold := range hybridThresholds {
		hybridResults = append(hybridResults, simulateGate(observed, threshold, false))
	}
	vectorResults := make([]thresholdResult, 0, len(vectorThresholds))
	for _, threshold := range vectorThresholds {
		vectorResults = append(vectorResults, simulateGate(observed, threshold, true))
	}
	separation := computeSeparation(observed)

	report := buildThresholdReport(providerLabel, activeModel, separation, hybridResults, vectorResults)
	reportPath := filepath.Join("reports", "retrieval-threshold-sweep.md")
	if err := os.MkdirAll(filepath.Dir(reportPath), 0o755); err != nil {
		t.Fatalf("create report directory: %v", err)
	}
	if err := os.WriteFile(reportPath, []byte(report), 0o644); err != nil {
		t.Fatalf("write threshold report: %v", err)
	}
	t.Logf("report: %s", reportPath)
	t.Logf("separation: %+v", separation)
	for _, result := range hybridResults {
		t.Logf("hybrid threshold=%.2f recall@8=%.3f empty=%.3f unanswerable_fp=%.3f",
			result.Threshold, result.RecallAt8, result.EmptyRate, result.UnanswerableFalsePos)
	}
	for _, result := range vectorResults {
		t.Logf("vector threshold=%.2f recall@8=%.3f empty=%.3f unanswerable_fp=%.3f",
			result.Threshold, result.RecallAt8, result.EmptyRate, result.UnanswerableFalsePos)
	}
}

func observeUngated(
	t *testing.T,
	ctx context.Context,
	retrieval *journal.RetrievalService,
	seeded seededDataset,
	data Dataset,
) []observedQuery {
	t.Helper()

	observed := make([]observedQuery, 0, len(data.Queries))
	for _, query := range data.Queries {
		started := time.Now()
		retrieved, err := retrieval.Retrieve(ctx, seeded.userID, query.Query, 20)
		latency := time.Since(started)
		if err != nil {
			t.Fatalf("retrieve %s: %v", query.Key, err)
		}
		entries := make([]observedEntry, 0, len(retrieved))
		for _, entry := range retrieved {
			key, ok := journalKeyByID(seeded.journalKeys, entry.JournalID)
			if !ok {
				continue
			}
			entries = append(entries, observedEntry{
				Key:         key,
				HybridScore: entry.Score,
				VectorScore: entry.VectorScore,
			})
		}
		observed = append(observed, observedQuery{Query: query, Entries: entries, Latency: latency})
	}
	return observed
}

func simulateGate(observed []observedQuery, threshold float64, vectorGate bool) thresholdResult {
	cases := make([]RetrievalCaseResult, 0, len(observed))
	for _, item := range observed {
		keys := make([]string, 0, len(item.Entries))
		for _, entry := range item.Entries {
			score := entry.HybridScore
			if vectorGate {
				score = entry.VectorScore
			}
			if score < threshold {
				continue
			}
			keys = append(keys, entry.Key)
		}
		cases = append(cases, RetrievalCaseResult{
			Query:     item.Query,
			Retrieved: keys,
			Latency:   item.Latency,
		})
	}
	aggregate := AggregateResults(cases, ExpectedJournalKeys)
	return thresholdResult{
		Threshold:            threshold,
		RecallAt8:            aggregate.RecallAt8,
		EmptyRate:            aggregate.EmptyRate,
		UnanswerableFalsePos: aggregate.UnanswerableFalsePositiveRate,
	}
}

func computeSeparation(observed []observedQuery) scoreSeparation {
	var answerableHybrid, unanswerableHybrid []float64
	var answerableVector, unanswerableVector []float64
	maxAnswerableVector := 0.0
	minUnanswerableVector := 1.0

	for _, item := range observed {
		if len(item.Entries) == 0 {
			continue
		}
		top := item.Entries[0]
		if item.Query.Answerable {
			answerableHybrid = append(answerableHybrid, top.HybridScore)
			answerableVector = append(answerableVector, top.VectorScore)
			if top.VectorScore > maxAnswerableVector {
				maxAnswerableVector = top.VectorScore
			}
			continue
		}
		unanswerableHybrid = append(unanswerableHybrid, top.HybridScore)
		unanswerableVector = append(unanswerableVector, top.VectorScore)
		if top.VectorScore < minUnanswerableVector {
			minUnanswerableVector = top.VectorScore
		}
	}

	return scoreSeparation{
		AnswerableTopHybridP50:   medianFloat(answerableHybrid),
		UnanswerableTopHybridP50: medianFloat(unanswerableHybrid),
		AnswerableTopVectorP50:   medianFloat(answerableVector),
		UnanswerableTopVectorP50: medianFloat(unanswerableVector),
		AnswerableTopVectorMax:   maxAnswerableVector,
		UnanswerableTopVectorMin: minUnanswerableVector,
	}
}

func medianFloat(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	middle := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[middle]
	}
	return (sorted[middle-1] + sorted[middle]) / 2
}

func buildThresholdReport(
	provider, model string,
	separation scoreSeparation,
	hybrid, vector []thresholdResult,
) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "# Retrieval Threshold Sweep\n\n")
	fmt.Fprintf(&builder, "Generated: %s\n\n", time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&builder, "- Embedding provider: `%s`\n", provider)
	fmt.Fprintf(&builder, "- Embedding model: `%s`\n", model)
	fmt.Fprintf(&builder, "- Dataset: v1 (100 queries, 8 unanswerable)\n")
	fmt.Fprintf(&builder, "- Observation depth: top 20 candidates per query\n\n")

	fmt.Fprintf(&builder, "## Score separation\n\n")
	fmt.Fprintf(&builder, "| Signal | Answerable p50 | Unanswerable p50 |\n")
	fmt.Fprintf(&builder, "|---|---:|---:|\n")
	fmt.Fprintf(&builder, "| Hybrid score | %.3f | %.3f |\n",
		separation.AnswerableTopHybridP50, separation.UnanswerableTopHybridP50)
	fmt.Fprintf(&builder, "| Vector similarity | %.3f | %.3f |\n",
		separation.AnswerableTopVectorP50, separation.UnanswerableTopVectorP50)
	fmt.Fprintf(&builder, "\n- Maximum top vector similarity for answerable queries: `%.3f`\n", separation.AnswerableTopVectorMax)
	fmt.Fprintf(&builder, "- Minimum top vector similarity for unanswerable queries: `%.3f`\n", separation.UnanswerableTopVectorMin)
	fmt.Fprintf(&builder, "\nA useful gate needs the unanswerable distribution to sit below the answerable distribution. Overlap means no single global threshold can separate them.\n\n")

	fmt.Fprintf(&builder, "## Hybrid score gate\n\n")
	writeThresholdTable(&builder, hybrid)
	fmt.Fprintf(&builder, "\nThe hybrid score includes lexical overlap and recency, so it is inflated even when the query has no real answer.\n\n")

	fmt.Fprintf(&builder, "## Vector similarity gate\n\n")
	writeThresholdTable(&builder, vector)
	fmt.Fprintf(&builder, "\nText-only candidates have vector score 0 and are dropped while the gate is active.\n")
	return builder.String()
}

func writeThresholdTable(builder *strings.Builder, results []thresholdResult) {
	fmt.Fprintf(builder, "| Min score | Recall@8 | Answerable empty rate | Unanswerable FP |\n")
	fmt.Fprintf(builder, "|---:|---:|---:|---:|\n")
	for _, result := range results {
		fmt.Fprintf(builder, "| %.2f | %.3f | %.3f | %.3f |\n",
			result.Threshold,
			result.RecallAt8,
			result.EmptyRate,
			result.UnanswerableFalsePos,
		)
	}
}

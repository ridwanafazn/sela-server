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

	"github.com/ridwanafazn/sela-server/internal/modules/journal"
	"github.com/ridwanafazn/sela-server/internal/modules/memory"
	"github.com/ridwanafazn/sela-server/test/integration/testdb"
)

// TestGraphDiagnostic measures whether the v1 cross-entry failures are
// graph-shaped. It intentionally does not build a graph.
func TestGraphDiagnostic(t *testing.T) {
	if os.Getenv("GRAPH_DIAGNOSTIC") != "1" {
		t.Skip("set GRAPH_DIAGNOSTIC=1 to run the graph go/no-go diagnostic")
	}

	data, err := Load()
	if err != nil {
		t.Fatalf("load dataset: %v", err)
	}
	if problems := data.Validate(); len(problems) > 0 {
		t.Fatalf("dataset validation failed: %s", strings.Join(problems, "; "))
	}
	diagnostic, err := LoadGraphDiagnosticDataset()
	if err != nil {
		t.Fatalf("load graph annotation: %v", err)
	}
	if problems := diagnostic.Validate(data); len(problems) > 0 {
		t.Fatalf("graph annotation validation failed: %s", strings.Join(problems, "; "))
	}

	embeddingProvider, embeddingLabel, embeddingModel := evalEmbedding(t)
	llm, llmLabel, llmModel := evalLLM(t)
	chunkingVersion := journal.DefaultChunkOptions().Version()
	db, _ := testdb.New(t)
	ctx := t.Context()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	seeded := seedDataset(t, ctx, db.Gorm, data, embeddingProvider, embeddingModel, chunkingVersion, log)
	activeModel := activeEmbeddingModel(t, ctx, db.Gorm, seeded.userID)

	retrieval := journal.NewRetrievalService(
		journal.NewRepository(db.Gorm),
		embeddingProvider,
		activeModel,
		768,
		chunkingVersion,
		log,
	).WithExcerpts(true)
	memoryService := memory.NewService(memory.NewRepository(db.Gorm), log).
		WithEmbeddings(embeddingProvider, activeModel, 768)
	if _, err := memoryService.SetConsent(ctx, seeded.userID, true); err != nil {
		t.Fatalf("grant memory consent: %v", err)
	}

	crossQueries := filterQueries(data.Queries, func(query Query) bool {
		return query.Category == "cross_entry"
	})
	if len(crossQueries) == 0 {
		t.Fatal("no cross_entry queries")
	}
	t.Setenv("EVAL_GENERATION_PROGRESS_PATH", filepath.Join(t.TempDir(), "graph-progress.json"))
	started := time.Now()
	results := runGenerationCases(
		t, ctx, "graph-diagnostic", crossQueries, seeded, retrieval,
		memoryService, llm, llmModel, map[string]string{}, true, true,
	)
	t.Logf("graph diagnostic generation: cases=%d elapsed=%s",
		len(results), time.Since(started).Round(time.Second))

	byKey := make(map[string]GenerationCaseResult, len(results))
	for _, result := range results {
		byKey[result.Query.Key] = result
	}
	annotations := make(map[string]GraphQueryAnnotation, len(diagnostic.Queries))
	for _, annotation := range diagnostic.Queries {
		annotations[annotation.Key] = annotation
	}

	cases := make([]GraphDiagnosticCase, 0, len(crossQueries))
	for _, query := range crossQueries {
		annotation, ok := annotations[query.Key]
		if !ok {
			t.Fatalf("missing graph annotation for %s", query.Key)
		}
		generation, ok := byKey[query.Key]
		if !ok {
			t.Fatalf("missing generation result for %s", query.Key)
		}
		expected := UniqueKeys(query.ExpectedJournalKeys)
		retrievedSet := make(map[string]bool, len(generation.RetrievedJournalKeys))
		for _, key := range generation.RetrievedJournalKeys {
			retrievedSet[key] = true
		}
		var retrievedExpected, missing []string
		for _, key := range expected {
			if retrievedSet[key] {
				retrievedExpected = append(retrievedExpected, key)
			} else {
				missing = append(missing, key)
			}
		}
		sourceRecall := 1.0
		if len(expected) > 0 {
			sourceRecall = float64(len(retrievedExpected)) / float64(len(expected))
		}
		cases = append(cases, GraphDiagnosticCase{
			Annotation:        annotation,
			Query:             query,
			RetrievedExpected: retrievedExpected,
			MissingSources:    missing,
			SourceRecall:      sourceRecall,
			FullCoverage:      len(missing) == 0,
			Generation:        generation,
		})
	}

	report := BuildGraphDiagnosticReport(GraphDiagnosticReportMetadata{
		Dataset:           data,
		Diagnostic:        diagnostic,
		LLMProvider:       llmLabel,
		LLMModel:          llmModel,
		EmbeddingProvider: embeddingLabel,
		EmbeddingModel:    activeModel,
		Cases:             cases,
	})
	reportDir := os.Getenv("EVAL_GRAPH_DIAGNOSTIC_REPORT_DIR")
	if reportDir == "" {
		reportDir = "reports"
	}
	reportPath := os.Getenv("EVAL_GRAPH_DIAGNOSTIC_REPORT_PATH")
	if reportPath == "" {
		reportPath = filepath.Join(reportDir, "graph-diagnostic.md")
		if llmLabel == "fake" {
			reportPath = filepath.Join(reportDir, "graph-diagnostic-fake.md")
		}
	}
	if err := os.MkdirAll(filepath.Dir(reportPath), 0o755); err != nil {
		t.Fatalf("create report directory: %v", err)
	}
	if err := os.WriteFile(reportPath, []byte(report), 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}

	summary := SummarizeGraphDiagnostic(cases)
	decision, reasons := GraphDecision(summary)
	t.Logf("report: %s", reportPath)
	t.Logf("graph diagnostic: cases=%d relational=%d aggregation=%d coverage=%d/%d accuracy=%.3f relational_accuracy=%.3f",
		summary.Queries, summary.Relational, summary.Aggregation,
		summary.FullCoverage, summary.Queries, summary.Accuracy, summary.RelationalAccuracy)
	t.Logf("decision: %s (%s)", decision, strings.Join(reasons, "; "))
}

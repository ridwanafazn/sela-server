//go:build integration

package eval

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ridwanafazn/sela-server/internal/modules/journal"
	"github.com/ridwanafazn/sela-server/test/integration/testdb"
)

// TestCrossEntryCoverage measures expected-source coverage at retrieval depths
// 8, 12, and 20 on legacy, dev, and held-out test cross-entry queries.
func TestCrossEntryCoverage(t *testing.T) {
	if os.Getenv("CROSS_ENTRY_COVERAGE") != "1" {
		t.Skip("set CROSS_ENTRY_COVERAGE=1 to run the cross-entry coverage harness")
	}

	base, err := Load()
	if err != nil {
		t.Fatalf("load base dataset: %v", err)
	}
	if problems := base.Validate(); len(problems) > 0 {
		t.Fatalf("base dataset validation failed: %s", strings.Join(problems, "; "))
	}
	addendum, err := LoadCrossEntryAddendum()
	if err != nil {
		t.Fatalf("load addendum: %v", err)
	}
	if problems := addendum.Validate(base); len(problems) > 0 {
		t.Fatalf("addendum validation failed: %s", strings.Join(problems, "; "))
	}

	embeddingProvider, embeddingLabel, embeddingModel := evalEmbedding(t)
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
	).WithExcerpts(false)

	keyByID := make(map[string]string, len(seeded.journalKeys))
	for key, id := range seeded.journalKeys {
		keyByID[id] = key
	}

	type namedQuery struct {
		query Query
		split string
	}
	named := make([]namedQuery, 0, len(addendum.Queries)+12)
	for _, query := range base.Queries {
		if query.Category == "cross_entry" {
			named = append(named, namedQuery{query: query, split: "legacy_v1"})
		}
	}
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

	depths := []int{8, 12, 16, 20}
	cases := make([]CrossEntryCase, 0, len(named)*len(depths))
	for _, item := range named {
		expected := UniqueKeys(item.query.ExpectedJournalKeys)
		expectedSet := make(map[string]bool, len(expected))
		for _, key := range expected {
			expectedSet[key] = true
		}
		for _, depth := range depths {
			results, err := retrieval.Retrieve(ctx, seeded.userID, item.query.Query, depth)
			if err != nil {
				t.Fatalf("retrieve %s at depth %d: %v", item.query.Key, depth, err)
			}
			retrieved := make([]string, 0, len(results))
			for _, result := range results {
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
			precision := 0.0
			if len(retrieved) > 0 {
				precision = float64(len(retrievedExpected)) / float64(len(retrieved))
			}
			cases = append(cases, CrossEntryCase{
				Query:             item.query,
				Split:             item.split,
				Depth:             depth,
				Retrieved:         retrieved,
				RetrievedExpected: retrievedExpected,
				MissingExpected:   missing,
				SourceRecall:      recall,
				SourcePrecision:   precision,
				FullCoverage:      len(missing) == 0,
			})
		}
	}

	report := BuildCrossEntryCoverageReport(CrossEntryCoverageReportMetadata{
		Base:              base,
		Addendum:          addendum,
		EmbeddingProvider: embeddingLabel,
		EmbeddingModel:    activeModel,
		Cases:             cases,
	})
	reportDir := os.Getenv("EVAL_CROSS_ENTRY_REPORT_DIR")
	if reportDir == "" {
		reportDir = "reports"
	}
	reportPath := os.Getenv("EVAL_CROSS_ENTRY_REPORT_PATH")
	if reportPath == "" {
		reportPath = filepath.Join(reportDir, "cross-entry-coverage.md")
		if embeddingLabel == "fake" {
			reportPath = filepath.Join(reportDir, "cross-entry-coverage-fake.md")
		}
	}
	if err := os.MkdirAll(filepath.Dir(reportPath), 0o755); err != nil {
		t.Fatalf("create report directory: %v", err)
	}
	if err := os.WriteFile(reportPath, []byte(report), 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}

	t.Logf("report: %s", reportPath)
	for _, summary := range SummarizeCrossEntryCoverage(cases) {
		t.Logf("%s depth=%d: coverage=%d/%d recall=%.3f precision=%.3f returned=%.1f",
			summary.Split, summary.Depth, summary.FullCoverage, summary.Cases,
			summary.MeanRecall, summary.MeanPrecision, summary.MeanReturned)
	}
}

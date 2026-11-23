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

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/ridwanafazn/sela-server/internal/modules/conversation"
	"github.com/ridwanafazn/sela-server/internal/modules/journal"
	"github.com/ridwanafazn/sela-server/test/integration/testdb"
)

func TestLongJournalEvaluation(t *testing.T) {
	if os.Getenv("LONG_JOURNAL_EVAL") != "1" {
		t.Skip("set LONG_JOURNAL_EVAL=1 to run the long-journal evaluation")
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

	longKeys, longQueries := seedLongJournals(t, ctx, db.Gorm, seeded.userID)
	embeddingService := journal.NewEmbeddingService(
		journal.NewRepository(db.Gorm),
		provider,
		activeModel,
		"eval",
		768,
		nil,
		log,
	)
	for _, id := range longKeys {
		if err := embeddingService.ProcessJournal(ctx, id); err != nil {
			t.Fatalf("embed long journal: %v", err)
		}
	}

	retrieval := journal.NewRetrievalService(
		journal.NewRepository(db.Gorm),
		provider,
		activeModel,
		768,
		chunkingVersion,
		log,
	)

	var recallSum float64
	var mrrSum float64
	var retrievedLong []journal.RetrievedJournal
	for _, query := range longQueries {
		results, err := retrieval.Retrieve(ctx, seeded.userID, query.text, 8)
		if err != nil {
			t.Fatalf("retrieve long query: %v", err)
		}
		rank := 0
		for index, entry := range results {
			if entry.JournalID == query.journalID {
				rank = index + 1
				break
			}
		}
		if rank > 0 {
			recallSum++
			mrrSum += 1 / float64(rank)
		}
		if len(retrievedLong) == 0 {
			retrievedLong = results
		}
	}
	recall := recallSum / float64(len(longQueries))
	mrr := mrrSum / float64(len(longQueries))

	chunkPrompt, err := conversation.BuildSystemPrompt("en", "adaptive", retrievedLong, nil, "")
	if err != nil {
		t.Fatalf("build chunk prompt: %v", err)
	}
	wholeEntries := make([]journal.RetrievedJournal, len(retrievedLong))
	copy(wholeEntries, retrievedLong)
	for index := range wholeEntries {
		wholeEntries[index].Excerpt = ""
	}
	wholePrompt, err := conversation.BuildSystemPrompt("en", "adaptive", wholeEntries, nil, "")
	if err != nil {
		t.Fatalf("build whole prompt: %v", err)
	}
	chunkCoverage := countLongMarkers(chunkPrompt)
	wholeCoverage := countLongMarkers(wholePrompt)

	report := buildLongJournalReport(providerLabel, activeModel, recall, mrr, chunkCoverage, wholeCoverage)
	reportPath := filepath.Join("reports", "long-journal-eval.md")
	if err := os.MkdirAll(filepath.Dir(reportPath), 0o755); err != nil {
		t.Fatalf("create report directory: %v", err)
	}
	if err := os.WriteFile(reportPath, []byte(report), 0o644); err != nil {
		t.Fatalf("write long-journal report: %v", err)
	}
	t.Logf("report: %s", reportPath)
	t.Logf("retrieval Recall@8=%.3f MRR=%.3f chunk_coverage=%d whole_coverage=%d", recall, mrr, chunkCoverage, wholeCoverage)
}

type longQuery struct {
	journalID string
	text      string
}

func seedLongJournals(t *testing.T, ctx context.Context, db *gorm.DB, userID string) ([]string, []longQuery) {
	t.Helper()
	topics := []string{"sleep", "work", "family", "running", "writing", "health"}
	ids := make([]string, 0, len(topics))
	queries := make([]longQuery, 0, len(topics))
	for index, topic := range topics {
		id := uuid.NewString()
		marker := fmt.Sprintf("LONG_MARKER_%02d", index+1)
		var builder strings.Builder
		for builder.Len() < 10_000 {
			builder.WriteString("This entry reflects on " + topic + " and the small routines that support it. ")
		}
		builder.WriteString("\n" + marker + " late passage about " + topic + ".\n")
		content := builder.String()
		if err := db.Exec(
			`INSERT INTO journals
			 (id, user_id, title, content, entry_date, status, version)
			 VALUES (?, ?, ?, ?, ?::date, 'active', 1)`,
			id, userID, "Long "+topic, content, fmt.Sprintf("2026-%02d-15", index+1),
		).Error; err != nil {
			t.Fatalf("seed long journal %d: %v", index, err)
		}
		ids = append(ids, id)
		queries = append(queries, longQuery{journalID: id, text: "How do I handle " + topic + "? " + marker})
	}
	return ids, queries
}

func countLongMarkers(prompt string) int {
	count := 0
	for index := 1; index <= 6; index++ {
		if strings.Contains(prompt, fmt.Sprintf("LONG_MARKER_%02d", index)) {
			count++
		}
	}
	return count
}

func buildLongJournalReport(provider, model string, recall, mrr float64, chunkCoverage, wholeCoverage int) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "# Long-Journal Evaluation\n\n")
	fmt.Fprintf(&builder, "Generated: %s\n\n", time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&builder, "- Embedding provider: `%s`\n", provider)
	fmt.Fprintf(&builder, "- Embedding model: `%s`\n", model)
	fmt.Fprintf(&builder, "- Long journals: 6 x ~10,000 characters\n")
	fmt.Fprintf(&builder, "- Queries: 6, each targeting a late marker from one journal\n\n")
	fmt.Fprintf(&builder, "| Metric | Value |\n")
	fmt.Fprintf(&builder, "|---|---:|\n")
	fmt.Fprintf(&builder, "| Recall@8 | %.3f |\n", recall)
	fmt.Fprintf(&builder, "| MRR | %.3f |\n", mrr)
	fmt.Fprintf(&builder, "| Chunk prompt late-marker coverage | %d/6 |\n", chunkCoverage)
	fmt.Fprintf(&builder, "| Whole-journal prompt late-marker coverage | %d/6 |\n\n", wholeCoverage)
	fmt.Fprintf(&builder, "Chunk retrieval selects the best chunk per journal before the candidate limit. ")
	fmt.Fprintf(&builder, "The prompt coverage check then applies the same 4,000-token budget used by Companion. ")
	fmt.Fprintf(&builder, "Whole-journal context spends the budget on early sources; chunk context retains late passages.\n\n")
	fmt.Fprintf(&builder, "Generation-quality effect remains unmeasured; this report covers retrieval and context assembly only.\n")
	return builder.String()
}

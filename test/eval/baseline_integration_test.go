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
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/journal"
	"github.com/ridwanafazn/sela-server/internal/modules/memory"
	"github.com/ridwanafazn/sela-server/internal/shared/textquery"
	"github.com/ridwanafazn/sela-server/test/integration/testdb"
)

type seededDataset struct {
	userID      string
	journalKeys map[string]string
	memoryKeys  map[string]string
}

type methodResult struct {
	Name    string
	Results []RetrievalCaseResult
}

type failureCase struct {
	Method    string
	QueryKey  string
	Category  string
	Query     string
	Expected  []string
	Retrieved []string
	RecallAt8 float64
}

func TestRetrievalBaseline(t *testing.T) {
	if os.Getenv("EVAL_RETRIEVAL") != "1" {
		t.Skip("set EVAL_RETRIEVAL=1 to run the retrieval baseline")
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

	journalRepo := journal.NewRepository(db.Gorm)
	retrieval := journal.NewRetrievalService(
		journalRepo,
		provider,
		activeModel,
		768,
		chunkingVersion,
		log,
	)
	memoryService := memory.NewService(memory.NewRepository(db.Gorm), log).
		WithEmbeddings(provider, activeModel, 768)

	ftsResults := runFTSBaseline(t, ctx, journalRepo, seeded, data)
	vectorResults := runVectorBaseline(t, ctx, journalRepo, provider, activeModel, chunkingVersion, seeded, data)
	hybridResults := runHybridBaseline(t, ctx, retrieval, seeded, data)
	memoryNoConsent := runMemoryBaseline(t, ctx, memoryService, seeded, data)
	if _, err := memoryService.SetConsent(ctx, seeded.userID, true); err != nil {
		t.Fatalf("grant sensitive memory consent: %v", err)
	}
	memoryConsent := runMemoryBaseline(t, ctx, memoryService, seeded, data)

	sensitiveTotal, sensitivePass := sensitiveExclusion(memoryNoConsent, data)

	methods := []methodResult{
		{Name: "FTS only", Results: ftsResults},
		{Name: "Vector only", Results: vectorResults},
		{Name: "Hybrid", Results: hybridResults},
	}
	journalAggregates := make(map[string]Aggregate, len(methods))
	journalCategories := make(map[string]map[string]Aggregate, len(methods))
	for _, method := range methods {
		journalAggregates[method.Name] = AggregateResults(method.Results, ExpectedJournalKeys)
		journalCategories[method.Name] = AggregateByCategory(method.Results, ExpectedJournalKeys)
	}

	memoryFiltered := FilterToExpected(memoryConsent, ExpectedMemoryKeys)
	memoryAggregate := AggregateResults(memoryFiltered, ExpectedMemoryKeys)
	memoryCategories := AggregateByCategory(memoryFiltered, ExpectedMemoryKeys)

	report := buildReport(reportMetadata{
		Dataset:          data,
		Provider:         providerLabel,
		Model:            activeModel,
		ChunkingVersion:  chunkingVersion,
		Methods:          methods,
		Aggregates:       journalAggregates,
		Categories:       journalCategories,
		MemoryAggregate:  memoryAggregate,
		MemoryCategories: memoryCategories,
		SensitiveTotal:   sensitiveTotal,
		SensitivePass:    sensitivePass,
	})
	reportPath := os.Getenv("EVAL_REPORT_PATH")
	if reportPath == "" {
		reportPath = filepath.Join("reports", "retrieval-baseline.md")
		if providerLabel == "fake" {
			reportPath = filepath.Join("reports", "retrieval-baseline-fake.md")
		}
	}
	if err := os.MkdirAll(filepath.Dir(reportPath), 0o755); err != nil {
		t.Fatalf("create report directory: %v", err)
	}
	if err := os.WriteFile(reportPath, []byte(report), 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}

	hybrid := journalAggregates["Hybrid"]
	t.Logf("report: %s", reportPath)
	t.Logf("dataset: %s, journals=%d, memories=%d, queries=%d",
		data.Version, len(data.Journals), len(data.Memories), len(data.Queries))
	t.Logf("embedding: provider=%s model=%s", providerLabel, activeModel)
	t.Logf("hybrid: Recall@5=%.3f Recall@8=%.3f MRR@10=%.3f nDCG@8=%.3f P@8=%.3f R@8=%.3f empty=%.3f unanswerable_fp=%.3f avg=%s p95=%s",
		hybrid.RecallAt5,
		hybrid.RecallAt8,
		hybrid.MRRAt10,
		hybrid.NDCGAt8,
		hybrid.ContextPrecisionAt8,
		hybrid.ContextRecallAt8,
		hybrid.EmptyRate,
		hybrid.UnanswerableFalsePositiveRate,
		hybrid.AverageLatency.Round(time.Millisecond),
		hybrid.P95Latency.Round(time.Millisecond),
	)
	t.Logf("memory consent granted: Recall@8=%.3f MRR@10=%.3f; sensitive exclusion=%d/%d",
		memoryAggregate.RecallAt8,
		memoryAggregate.MRRAt10,
		sensitivePass,
		sensitiveTotal,
	)
}

func evalEmbedding(t *testing.T) (ai.EmbeddingProvider, string, string) {
	t.Helper()

	provider := strings.ToLower(strings.TrimSpace(os.Getenv("EVAL_EMBEDDING_PROVIDER")))
	if provider == "" || provider == "fake" {
		return ai.NewFakeEmbedding(768), "fake", "fake-embedding-768"
	}

	if provider == "ollama" {
		baseURL := strings.TrimSpace(os.Getenv("EVAL_EMBEDDING_BASE_URL"))
		if baseURL == "" {
			baseURL = "http://localhost:11434/v1"
		}
		model := strings.TrimSpace(os.Getenv("EVAL_EMBEDDING_MODEL"))
		if model == "" {
			model = "nomic-embed-text"
		}
		return ai.NewOpenAIEmbedding(baseURL, "", model, 768, 60*time.Second, 3), "ollama", model
	}

	if provider == "openai" || provider == "openai-compatible" {
		baseURL := strings.TrimSpace(os.Getenv("EVAL_EMBEDDING_BASE_URL"))
		model := strings.TrimSpace(os.Getenv("EVAL_EMBEDDING_MODEL"))
		if baseURL == "" || model == "" {
			t.Fatal("EVAL_EMBEDDING_BASE_URL and EVAL_EMBEDDING_MODEL are required for openai-compatible embeddings")
		}
		return ai.NewOpenAIEmbedding(
			baseURL,
			strings.TrimSpace(os.Getenv("EVAL_EMBEDDING_API_KEY")),
			model,
			768,
			60*time.Second,
			3,
		), "openai-compatible", model
	}

	t.Fatalf("unsupported EVAL_EMBEDDING_PROVIDER %q", provider)
	return nil, "", ""
}

func seedDataset(
	t *testing.T,
	ctx context.Context,
	db *gorm.DB,
	data Dataset,
	provider ai.EmbeddingProvider,
	configuredModel string,
	chunkingVersion string,
	log *slog.Logger,
) seededDataset {
	t.Helper()

	userID := uuid.NewString()
	if err := db.Exec(
		`INSERT INTO users (id, email, password_hash) VALUES (?, ?, ?)`,
		userID,
		"eval-"+userID+"@example.com",
		"not-a-real-password-hash",
	).Error; err != nil {
		t.Fatalf("seed user: %v", err)
	}

	journalKeys := make(map[string]string, len(data.Journals))
	for _, entry := range data.Journals {
		id := uuid.NewString()
		journalKeys[entry.Key] = id
		if err := db.Exec(
			`INSERT INTO journals
			 (id, user_id, title, content, entry_date, status, version)
			 VALUES (?, ?, ?, ?, ?::date, 'active', 1)`,
			id, userID, entry.Title, entry.Content, entry.EntryDate,
		).Error; err != nil {
			t.Fatalf("seed journal %s: %v", entry.Key, err)
		}
	}

	embeddingService := journal.NewEmbeddingService(
		journal.NewRepository(db),
		provider,
		configuredModel,
		"eval",
		768,
		nil,
		log,
	)
	for _, entry := range data.Journals {
		if err := embeddingService.ProcessJournal(ctx, journalKeys[entry.Key]); err != nil {
			t.Fatalf("embed journal %s: %v", entry.Key, err)
		}
	}

	now := time.Now().UTC()
	memoryEmbeddingService := memory.NewEmbeddingService(
		memory.NewRepository(db),
		provider,
		configuredModel,
		768,
		log,
	)
	memoryKeys := make(map[string]string, len(data.Memories))
	for _, entry := range data.Memories {
		id := uuid.NewString()
		memoryKeys[entry.Key] = id
		if err := db.Exec(
			`INSERT INTO personal_memories
			 (id, user_id, content, category, sensitivity, status, confidence,
			  source_count, supersedes_memory_id, last_confirmed_at, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULL, ?, ?, ?)`,
			id,
			userID,
			entry.Content,
			entry.Category,
			entry.Sensitivity,
			entry.Status,
			entry.Confidence,
			len(entry.SourceJournalKeys),
			now,
			now,
			now,
		).Error; err != nil {
			t.Fatalf("seed memory %s: %v", entry.Key, err)
		}
		if err := memoryEmbeddingService.ProcessMemory(ctx, id); err != nil {
			t.Fatalf("embed memory %s: %v", entry.Key, err)
		}
		for _, sourceKey := range entry.SourceJournalKeys {
			sourceID, ok := journalKeys[sourceKey]
			if !ok {
				t.Fatalf("memory %s references unknown journal %s", entry.Key, sourceKey)
			}
			if err := db.Exec(
				`INSERT INTO memory_sources
				 (id, memory_id, journal_id, message_id, source_excerpt, created_at)
				 VALUES (?, ?, ?, NULL, NULL, ?)`,
				uuid.NewString(), id, sourceID, now,
			).Error; err != nil {
				t.Fatalf("seed memory source %s -> %s: %v", entry.Key, sourceKey, err)
			}
		}
	}

	return seededDataset{
		userID:      userID,
		journalKeys: journalKeys,
		memoryKeys:  memoryKeys,
	}
}

func activeEmbeddingModel(t *testing.T, ctx context.Context, db *gorm.DB, userID string) string {
	t.Helper()

	var models []string
	if err := db.WithContext(ctx).Raw(
		`SELECT DISTINCT embedding_model
		 FROM journal_embeddings
		 WHERE user_id = ?`,
		userID,
	).Scan(&models).Error; err != nil {
		t.Fatalf("read active embedding model: %v", err)
	}
	if len(models) != 1 || strings.TrimSpace(models[0]) == "" {
		t.Fatalf("embedding models = %v, want exactly one", models)
	}
	return models[0]
}

func runFTSBaseline(t *testing.T, ctx context.Context, repo *journal.Repository, seeded seededDataset, data Dataset) []RetrievalCaseResult {
	t.Helper()

	results := make([]RetrievalCaseResult, 0, len(data.Queries))
	for _, query := range data.Queries {
		started := time.Now()
		candidates, err := repo.TextCandidates(ctx, seeded.userID, textquery.Query(query.Query), 10)
		latency := time.Since(started)
		if err != nil {
			t.Fatalf("FTS query %s: %v", query.Key, err)
		}
		results = append(results, RetrievalCaseResult{
			Query:     query,
			Retrieved: journalKeysForCandidates(candidates, seeded.journalKeys),
			Latency:   latency,
		})
	}
	return results
}

func runVectorBaseline(
	t *testing.T,
	ctx context.Context,
	repo *journal.Repository,
	provider ai.EmbeddingProvider,
	model string,
	chunkingVersion string,
	seeded seededDataset,
	data Dataset,
) []RetrievalCaseResult {
	t.Helper()

	results := make([]RetrievalCaseResult, 0, len(data.Queries))
	for _, query := range data.Queries {
		started := time.Now()
		response, err := provider.Embed(ctx, ai.EmbeddingRequest{
			Model: model,
			Texts: []string{query.Query},
		})
		if err != nil {
			t.Fatalf("embed query %s: %v", query.Key, err)
		}
		if len(response.Embeddings) != 1 || len(response.Embeddings[0]) != 768 {
			t.Fatalf("query %s embedding shape is invalid", query.Key)
		}
		candidates, err := repo.VectorCandidates(
			ctx,
			seeded.userID,
			vectorLiteral(response.Embeddings[0]),
			model,
			chunkingVersion,
			30,
		)
		latency := time.Since(started)
		if err != nil {
			t.Fatalf("vector query %s: %v", query.Key, err)
		}
		retrieved := journalKeysForCandidates(candidates, seeded.journalKeys)
		if len(retrieved) > 10 {
			retrieved = retrieved[:10]
		}
		results = append(results, RetrievalCaseResult{
			Query:     query,
			Retrieved: retrieved,
			Latency:   latency,
		})
	}
	return results
}

func runHybridBaseline(t *testing.T, ctx context.Context, retrieval *journal.RetrievalService, seeded seededDataset, data Dataset) []RetrievalCaseResult {
	t.Helper()

	results := make([]RetrievalCaseResult, 0, len(data.Queries))
	for _, query := range data.Queries {
		started := time.Now()
		retrieved, err := retrieval.Retrieve(ctx, seeded.userID, query.Query, 10)
		latency := time.Since(started)
		if err != nil {
			t.Fatalf("hybrid query %s: %v", query.Key, err)
		}
		keys := make([]string, 0, len(retrieved))
		for _, entry := range retrieved {
			if key, ok := journalKeyByID(seeded.journalKeys, entry.JournalID); ok {
				keys = append(keys, key)
			}
		}
		results = append(results, RetrievalCaseResult{
			Query:     query,
			Retrieved: keys,
			Latency:   latency,
		})
	}
	return results
}

func runMemoryBaseline(t *testing.T, ctx context.Context, service *memory.Service, seeded seededDataset, data Dataset) []RetrievalCaseResult {
	t.Helper()

	results := make([]RetrievalCaseResult, 0, len(data.Queries))
	for _, query := range data.Queries {
		started := time.Now()
		retrieved, err := service.Retrieve(ctx, seeded.userID, query.Query, 10)
		latency := time.Since(started)
		if err != nil {
			t.Fatalf("memory query %s: %v", query.Key, err)
		}
		keys := make([]string, 0, len(retrieved))
		for _, entry := range retrieved {
			if key, ok := memoryKeyByID(seeded.memoryKeys, entry.ID); ok {
				keys = append(keys, key)
			}
		}
		results = append(results, RetrievalCaseResult{
			Query:     query,
			Retrieved: keys,
			Latency:   latency,
		})
	}
	return results
}

func sensitiveExclusion(results []RetrievalCaseResult, data Dataset) (total, passed int) {
	for index, query := range data.Queries {
		if !query.RequiresSensitiveConsent {
			continue
		}
		total++
		expected := UniqueKeys(query.ExpectedMemoryKeys)
		leaked := false
		for _, key := range results[index].Retrieved {
			if contains(expected, key) {
				leaked = true
				break
			}
		}
		if !leaked {
			passed++
		}
	}
	return total, passed
}

func journalKeysForCandidates(candidates []journal.Candidate, journalKeys map[string]string) []string {
	keys := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		if key, ok := journalKeyByID(journalKeys, candidate.JournalID); ok {
			keys = append(keys, key)
		}
	}
	return keys
}

func journalKeyByID(journalKeys map[string]string, id string) (string, bool) {
	for key, value := range journalKeys {
		if value == id {
			return key, true
		}
	}
	return "", false
}

func memoryKeyByID(memoryKeys map[string]string, id string) (string, bool) {
	for key, value := range memoryKeys {
		if value == id {
			return key, true
		}
	}
	return "", false
}

func vectorLiteral(values []float32) string {
	var builder strings.Builder
	builder.WriteByte('[')
	for index, value := range values {
		if index > 0 {
			builder.WriteByte(',')
		}
		builder.WriteString(strconv.FormatFloat(float64(value), 'f', -1, 32))
	}
	builder.WriteByte(']')
	return builder.String()
}

type reportMetadata struct {
	Dataset          Dataset
	Provider         string
	Model            string
	ChunkingVersion  string
	Methods          []methodResult
	Aggregates       map[string]Aggregate
	Categories       map[string]map[string]Aggregate
	MemoryAggregate  Aggregate
	MemoryCategories map[string]Aggregate
	SensitiveTotal   int
	SensitivePass    int
}

func buildReport(meta reportMetadata) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "# Retrieval Baseline Report\n\n")
	fmt.Fprintf(&builder, "Generated: %s\n\n", time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&builder, "- Dataset: `%s`\n", meta.Dataset.Version)
	fmt.Fprintf(&builder, "- Journals: %d\n", len(meta.Dataset.Journals))
	fmt.Fprintf(&builder, "- Memories: %d\n", len(meta.Dataset.Memories))
	fmt.Fprintf(&builder, "- Queries: %d\n", len(meta.Dataset.Queries))
	fmt.Fprintf(&builder, "- Embedding provider: `%s`\n", meta.Provider)
	fmt.Fprintf(&builder, "- Embedding model: `%s`\n", meta.Model)
	fmt.Fprintf(&builder, "- Chunking version: `%s`\n", meta.ChunkingVersion)
	fmt.Fprintf(&builder, "- Database: disposable PostgreSQL test database\n\n")

	fmt.Fprintf(&builder, "## Overall\n\n")
	fmt.Fprintf(&builder, "| Method | Queries | Answerable | Recall@5 | Recall@8 | MRR@10 | nDCG@8 | Context P@8 | Context R@8 | Empty | Unanswerable FP | Avg latency | P95 latency |\n")
	fmt.Fprintf(&builder, "|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|\n")
	for _, method := range meta.Methods {
		writeAggregateRow(&builder, method.Name, meta.Aggregates[method.Name])
	}
	writeAggregateRow(&builder, "Memory hybrid (consent)", meta.MemoryAggregate)
	fmt.Fprintf(&builder, "\n")

	for _, method := range meta.Methods {
		fmt.Fprintf(&builder, "## %s by category\n\n", method.Name)
		fmt.Fprintf(&builder, "| Category | Queries | Recall@5 | Recall@8 | MRR@10 | nDCG@8 | Context P@8 | Context R@8 |\n")
		fmt.Fprintf(&builder, "|---|---:|---:|---:|---:|---:|---:|---:|\n")
		categories := meta.Categories[method.Name]
		for _, category := range sortedAggregateKeys(categories) {
			writeCategoryRow(&builder, category, categories[category])
		}
		fmt.Fprintf(&builder, "\n")
	}

	fmt.Fprintf(&builder, "## Memory by category (consent granted)\n\n")
	fmt.Fprintf(&builder, "| Category | Queries | Recall@5 | Recall@8 | MRR@10 | nDCG@8 | Context P@8 | Context R@8 |\n")
	fmt.Fprintf(&builder, "|---|---:|---:|---:|---:|---:|---:|---:|\n")
	for _, category := range sortedAggregateKeys(meta.MemoryCategories) {
		writeCategoryRow(&builder, category, meta.MemoryCategories[category])
	}
	fmt.Fprintf(&builder, "\n")
	fmt.Fprintf(&builder, "Sensitive-memory exclusion without consent: **%d/%d** queries passed.\n\n",
		meta.SensitivePass, meta.SensitiveTotal)

	fmt.Fprintf(&builder, "## Failure examples\n\n")
	for _, method := range meta.Methods {
		failures := collectFailures(method.Name, method.Results)
		fmt.Fprintf(&builder, "### %s\n\n", method.Name)
		if len(failures) == 0 {
			fmt.Fprintf(&builder, "No Recall@8 failures in this run.\n\n")
			continue
		}
		fmt.Fprintf(&builder, "| Query | Category | Query text | Expected | Retrieved | Recall@8 |\n")
		fmt.Fprintf(&builder, "|---|---|---|---|---|---:|\n")
		for _, failure := range failures {
			fmt.Fprintf(&builder, "| %s | %s | %s | %s | %s | %.2f |\n",
				failure.QueryKey,
				failure.Category,
				escapeTableCell(failure.Query),
				strings.Join(failure.Expected, ", "),
				strings.Join(failure.Retrieved, ", "),
				failure.RecallAt8,
			)
		}
		fmt.Fprintf(&builder, "\n")
	}

	fmt.Fprintf(&builder, "## Method notes\n\n")
	fmt.Fprintf(&builder, "- **FTS only** uses the generated journal `search_vector` and `websearch_to_tsquery` with OR terms.\n")
	fmt.Fprintf(&builder, "- **Vector only** embeds the query, retrieves top-30 chunk candidates, keeps the best chunk per journal, then takes top-10.\n")
	fmt.Fprintf(&builder, "- **Hybrid** is the production Companion retrieval path: FTS plus vector, weighted score, recency, and top-10.\n")
	fmt.Fprintf(&builder, "- **Memory hybrid** ranks full-text, vector similarity, recency, confidence, and status in SQL with consent and source eligibility filters.\n")
	fmt.Fprintf(&builder, "- **Unanswerable FP** is the fraction of unanswerable queries that returned any result.\n")
	fmt.Fprintf(&builder, "- Empty rate is the fraction of answerable queries with zero results.\n")
	fmt.Fprintf(&builder, "- The baseline embeds raw text. Some models (for example `nomic-embed-text` and Gemini embeddings) recommend task-specific prefixes or task types; the current adapter does not send them. This should be evaluated in P2.\n")
	fmt.Fprintf(&builder, "- Fake embeddings are deterministic and suitable only for harness validation, not semantic quality claims.\n")
	return builder.String()
}

func writeAggregateRow(builder *strings.Builder, name string, aggregate Aggregate) {
	fmt.Fprintf(builder, "| %s | %d | %d | %.3f | %.3f | %.3f | %.3f | %.3f | %.3f | %.3f | %.3f | %s | %s |\n",
		name,
		aggregate.Queries,
		aggregate.Answerable,
		aggregate.RecallAt5,
		aggregate.RecallAt8,
		aggregate.MRRAt10,
		aggregate.NDCGAt8,
		aggregate.ContextPrecisionAt8,
		aggregate.ContextRecallAt8,
		aggregate.EmptyRate,
		aggregate.UnanswerableFalsePositiveRate,
		aggregate.AverageLatency.Round(time.Millisecond),
		aggregate.P95Latency.Round(time.Millisecond),
	)
}

func writeCategoryRow(builder *strings.Builder, category string, aggregate Aggregate) {
	fmt.Fprintf(builder, "| %s | %d | %.3f | %.3f | %.3f | %.3f | %.3f | %.3f |\n",
		category,
		aggregate.Queries,
		aggregate.RecallAt5,
		aggregate.RecallAt8,
		aggregate.MRRAt10,
		aggregate.NDCGAt8,
		aggregate.ContextPrecisionAt8,
		aggregate.ContextRecallAt8,
	)
}

func sortedAggregateKeys(values map[string]Aggregate) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func collectFailures(method string, results []RetrievalCaseResult) []failureCase {
	var failures []failureCase
	for _, result := range results {
		expected := UniqueKeys(result.Query.ExpectedJournalKeys)
		if len(expected) == 0 {
			continue
		}
		recall := recallAtK(result.Retrieved, expected, 8)
		if recall >= 1 {
			continue
		}
		failures = append(failures, failureCase{
			Method:    method,
			QueryKey:  result.Query.Key,
			Category:  result.Query.Category,
			Query:     result.Query.Query,
			Expected:  expected,
			Retrieved: result.Retrieved,
			RecallAt8: recall,
		})
	}
	sort.Slice(failures, func(i, j int) bool {
		if failures[i].Category != failures[j].Category {
			return failures[i].Category < failures[j].Category
		}
		return failures[i].QueryKey < failures[j].QueryKey
	})
	if len(failures) > 10 {
		failures = failures[:10]
	}
	return failures
}

func escapeTableCell(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(value, "|", "\\|"), "\n", " ")
}

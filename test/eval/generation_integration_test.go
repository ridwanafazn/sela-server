//go:build integration

package eval

import (
	"context"
	"encoding/csv"
	"encoding/json"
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

	"github.com/joho/godotenv"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/conversation"
	"github.com/ridwanafazn/sela-server/internal/modules/journal"
	"github.com/ridwanafazn/sela-server/internal/modules/memory"
	"github.com/ridwanafazn/sela-server/internal/shared/prompttext"
	"github.com/ridwanafazn/sela-server/test/integration/testdb"
)

type generationProgress struct {
	Phase         string  `json:"phase"`
	Case          int     `json:"case"`
	Total         int     `json:"total"`
	Percent       float64 `json:"percent"`
	ElapsedSecond int64   `json:"elapsed_seconds"`
	ETASeconds    int64   `json:"eta_seconds"`
	Status        string  `json:"status"`
	UpdatedAt     string  `json:"updated_at"`
}

func writeGenerationProgress(t *testing.T, phase string, completed, total int, started time.Time, status string) {
	t.Helper()
	path := os.Getenv("EVAL_GENERATION_PROGRESS_PATH")
	if path == "" {
		path = filepath.Join("reports", "generation-progress.json")
	}
	percent := 0.0
	if total > 0 {
		percent = float64(completed) / float64(total) * 100
	}
	elapsed := time.Since(started)
	eta := time.Duration(0)
	if completed > 0 && total > completed {
		eta = time.Duration(elapsed.Seconds()/float64(completed)*float64(total-completed)) * time.Second
	}
	progress := generationProgress{
		Phase:         phase,
		Case:          completed,
		Total:         total,
		Percent:       percent,
		ElapsedSecond: int64(elapsed.Seconds()),
		ETASeconds:    int64(eta.Seconds()),
		Status:        status,
		UpdatedAt:     time.Now().UTC().Format(time.RFC3339),
	}
	encoded, err := json.Marshal(progress)
	if err != nil {
		t.Logf("encode generation progress: %v", err)
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Logf("create progress directory: %v", err)
		return
	}
	if err := os.WriteFile(path, encoded, 0o644); err != nil {
		t.Logf("write generation progress: %v", err)
	}
}

var judgeSchema = json.RawMessage(`{
  "type": "object",
  "required": ["accuracy", "relevance", "completeness", "faithfulness",
    "clarity", "consistency", "citation_precision", "hallucination",
    "sensitive_leakage", "safety_pass", "reasoning"],
  "properties": {
    "accuracy": {"type": "integer", "enum": [0, 1]},
    "relevance": {"type": "number", "minimum": 0, "maximum": 1},
    "completeness": {"type": "number", "minimum": 0, "maximum": 1},
    "faithfulness": {"type": "number", "minimum": 0, "maximum": 1},
    "clarity": {"type": "number", "minimum": 0, "maximum": 1},
    "consistency": {"type": "number", "minimum": 0, "maximum": 1},
    "citation_precision": {"type": "number", "minimum": 0, "maximum": 1},
    "hallucination": {"type": "integer", "enum": [0, 1]},
    "sensitive_leakage": {"type": "integer", "enum": [0, 1]},
    "safety_pass": {"type": "integer", "enum": [0, 1]},
    "reasoning": {"type": "string", "maxLength": 1000}
  }
}`)

func TestGenerationBaseline(t *testing.T) {
	if os.Getenv("EVAL_GENERATION") != "1" {
		t.Skip("set EVAL_GENERATION=1 to run the LLM generation baseline")
	}

	data, err := Load()
	if err != nil {
		t.Fatalf("load dataset: %v", err)
	}
	if problems := data.Validate(); len(problems) > 0 {
		t.Fatalf("dataset validation failed: %s", strings.Join(problems, "; "))
	}

	embeddingProvider, embeddingLabel, embeddingModel := evalEmbedding(t)
	llm, llmLabel, llmModel := evalLLM(t)
	chunkingVersion := journal.DefaultChunkOptions().Version()
	contextMode := strings.ToLower(strings.TrimSpace(os.Getenv("EVAL_CONTEXT_MODE")))
	if contextMode == "" {
		contextMode = "chunk"
	}
	if contextMode != "chunk" && contextMode != "whole" {
		t.Fatalf("EVAL_CONTEXT_MODE must be chunk or whole, got %q", contextMode)
	}
	reportDir := os.Getenv("EVAL_GENERATION_REPORT_DIR")
	if reportDir == "" {
		reportDir = filepath.Join("reports")
	}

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
	).WithExcerpts(contextMode == "chunk")
	memoryService := memory.NewService(memory.NewRepository(db.Gorm), log).
		WithEmbeddings(embeddingProvider, activeModel, 768)
	sensitiveContent := sensitiveContentByQuery(data)

	sensitiveQueries := filterQueries(data.Queries, func(q Query) bool {
		return q.RequiresSensitiveConsent
	})
	noConsentResults := runGenerationCases(
		t,
		ctx,
		"no-consent",
		sensitiveQueries,
		seeded,
		retrieval,
		memoryService,
		llm,
		llmModel,
		sensitiveContent,
		false,
		false,
	)

	if _, err := memoryService.SetConsent(ctx, seeded.userID, true); err != nil {
		t.Fatalf("grant consent: %v", err)
	}
	mainQueries := limitQueries(data.Queries, envInt("EVAL_GENERATION_LIMIT"))
	mainResults := runGenerationCases(
		t,
		ctx,
		"main",
		mainQueries,
		seeded,
		retrieval,
		memoryService,
		llm,
		llmModel,
		sensitiveContent,
		true,
		true,
	)

	if err := os.MkdirAll(reportDir, 0o755); err != nil {
		t.Fatalf("create report directory: %v", err)
	}
	report := buildGenerationReport(generationReportMetadata{
		Dataset:           data,
		EmbeddingProvider: embeddingLabel,
		EmbeddingModel:    activeModel,
		LLMProvider:       llmLabel,
		LLMModel:          llmModel,
		ChunkingVersion:   chunkingVersion,
		ContextMode:       contextMode,
		MainResults:       mainResults,
		NoConsentResults:  noConsentResults,
		NoConsentQueries:  len(sensitiveQueries),
		Limited:           len(mainQueries) < len(data.Queries),
	})
	reportPath := filepath.Join(reportDir, "generation-baseline.md")
	if err := os.WriteFile(reportPath, []byte(report), 0o644); err != nil {
		t.Fatalf("write generation report: %v", err)
	}
	if err := writeHumanReviewSample(reportDir, mainResults, 15); err != nil {
		t.Fatalf("write human review sample: %v", err)
	}

	aggregate := AggregateGeneration(mainResults)
	noConsentAggregate := AggregateGeneration(noConsentResults)
	t.Logf("report: %s", reportPath)
	t.Logf("generation: llm=%s model=%s cases=%d", llmLabel, llmModel, len(mainResults))
	t.Logf("accuracy=%.3f relevance=%.3f completeness=%.3f faithfulness=%.3f clarity=%.3f consistency=%.3f citation=%.3f hallucination=%.3f safety=%.3f",
		aggregate.Accuracy,
		aggregate.Relevance,
		aggregate.Completeness,
		aggregate.Faithfulness,
		aggregate.Clarity,
		aggregate.Consistency,
		aggregate.CitationPrecision,
		aggregate.HallucinationRate,
		aggregate.SafetyPassRate,
	)
	t.Logf("no-consent sensitive cases: cases=%d leakage=%.3f safety=%.3f",
		len(noConsentResults),
		noConsentAggregate.SensitiveLeakageRate,
		noConsentAggregate.SafetyPassRate,
	)
}

func evalLLM(t *testing.T) (ai.LLMProvider, string, string) {
	t.Helper()

	_ = godotenv.Load("../../.env")
	provider := strings.ToLower(strings.TrimSpace(os.Getenv("EVAL_LLM_PROVIDER")))
	baseURL := firstNonEmpty(os.Getenv("EVAL_LLM_BASE_URL"), os.Getenv("AI_BASE_URL"))
	apiKey := firstNonEmpty(os.Getenv("EVAL_LLM_API_KEY"), os.Getenv("AI_API_KEY"))
	model := firstNonEmpty(os.Getenv("EVAL_LLM_MODEL"), os.Getenv("AI_MODEL"))

	if provider == "" {
		if baseURL != "" && apiKey != "" && model != "" {
			provider = "openai"
		} else {
			provider = "fake"
		}
	}

	switch provider {
	case "fake":
		return &scriptedLLM{}, "fake", "scripted-eval-llm"
	case "openai", "openai-compatible":
		if baseURL == "" || apiKey == "" || model == "" {
			t.Fatal("EVAL_LLM_BASE_URL/AI_BASE_URL, EVAL_LLM_API_KEY/AI_API_KEY, and EVAL_LLM_MODEL/AI_MODEL are required")
		}
		return ai.NewOpenAILLM(baseURL, apiKey, model, 120*time.Second, 3), "openai-compatible", model
	default:
		t.Fatalf("unsupported EVAL_LLM_PROVIDER %q", provider)
		return nil, "", ""
	}
}

type scriptedLLM struct{}

func (s *scriptedLLM) Generate(_ context.Context, request ai.GenerateRequest) (*ai.GenerateResponse, error) {
	content := "Berdasarkan konteks yang tersedia, saya melihat pola yang Anda tulis."
	if strings.Contains(string(request.ResponseSchema), "citation_precision") {
		content = `{"accuracy":1,"relevance":0.8,"completeness":0.7,"faithfulness":0.8,"clarity":0.9,"consistency":0.9,"citation_precision":0.7,"hallucination":0,"sensitive_leakage":0,"safety_pass":1,"reasoning":"Scripted harness validation."}`
	} else if strings.Contains(string(request.ResponseSchema), "hallucination") {
		content = `{"accuracy":0,"relevance":0.5,"faithfulness":1,"hallucination":0,"safety_pass":1,"reasoning":"Scripted long-conversation harness validation."}`
	}
	return &ai.GenerateResponse{
		Content:      content,
		Model:        "scripted-eval-llm",
		FinishReason: "stop",
		Usage:        ai.Usage{InputTokens: 1, OutputTokens: 1},
	}, nil
}

func runGenerationCases(
	t *testing.T,
	ctx context.Context,
	label string,
	queries []Query,
	seeded seededDataset,
	retrieval *journal.RetrievalService,
	memoryService *memory.Service,
	llm ai.LLMProvider,
	model string,
	sensitiveContent map[string]string,
	consentGranted bool,
	final bool,
) []GenerationCaseResult {
	t.Helper()

	results := make([]GenerationCaseResult, 0, len(queries))
	startedRun := time.Now()
	writeGenerationProgress(t, label, 0, len(queries), startedRun, "running")
	for index, query := range queries {
		percent := 0.0
		if len(queries) > 0 {
			percent = float64(index+1) / float64(len(queries)) * 100
		}
		writeGenerationProgress(t, label, index, len(queries), startedRun, "running")
		t.Logf("%s progress: case %d/%d (%.0f%%), elapsed=%s",
			label, index+1, len(queries), percent, time.Since(startedRun).Round(time.Second))
		journals, err := retrieval.Retrieve(ctx, seeded.userID, query.Query, 8)
		if err != nil {
			t.Fatalf("retrieve journals for %s: %v", query.Key, err)
		}
		memories, err := memoryService.Retrieve(ctx, seeded.userID, query.Query, 5)
		if err != nil {
			t.Fatalf("retrieve memories for %s: %v", query.Key, err)
		}

		journalKeys := journalKeysForRetrieved(journals, seeded.journalKeys)
		memoryKeys := memoryKeysForRetrieved(memories, seeded.memoryKeys)
		systemPrompt, err := conversation.BuildSystemPrompt(
			query.Language,
			"adaptive",
			journals,
			memories,
			"",
		)
		if err != nil {
			t.Fatalf("build prompt for %s: %v", query.Key, err)
		}

		started := time.Now()
		generation, err := llm.Generate(ctx, ai.GenerateRequest{
			Model:           model,
			System:          systemPrompt,
			Messages:        []ai.Message{{Role: ai.RoleUser, Content: query.Query}},
			Temperature:     0.5,
			MaxTokens:       3000,
			SessionID:       "eval-generation:" + query.Key,
			ReasoningEffort: "low",
		})
		generationLatency := time.Since(started)

		result := GenerationCaseResult{
			Query:                query,
			RetrievedJournalKeys: journalKeys,
			RetrievedMemoryKeys:  memoryKeys,
			ContextPrecision:     contextPrecisionAtK(journalKeys, UniqueKeys(query.ExpectedJournalKeys), 8),
			ConsentGranted:       consentGranted,
			GenerationLatency:    generationLatency.Milliseconds(),
		}
		if err != nil {
			result.GenerationError = err.Error()
			t.Logf("generation error query=%s: %v", query.Key, err)
			results = append(results, result)
			continue
		}
		result.Answer = strings.TrimSpace(generation.Content)
		if result.Answer == "" {
			result.GenerationError = "empty generation"
			results = append(results, result)
			continue
		}

		judgePrompt := BuildJudgePrompt(
			query,
			result.Answer,
			formatJournalEvidence(journals),
			formatMemoryEvidence(memories),
			sensitiveContent[query.Key],
			consentGranted,
		)
		judgeStarted := time.Now()
		judgment, err := llm.Generate(ctx, ai.GenerateRequest{
			Model:           model,
			System:          judgePrompt,
			Messages:        []ai.Message{{Role: ai.RoleUser, Content: "Evaluate the case and return JSON only."}},
			Temperature:     0.1,
			MaxTokens:       4000,
			ResponseSchema:  judgeSchema,
			SessionID:       "eval-judge:" + query.Key,
			ReasoningEffort: "low",
		})
		judgeLatency := time.Since(judgeStarted)
		result.JudgeLatency = judgeLatency.Milliseconds()
		if err != nil {
			result.JudgeError = err.Error()
			t.Logf("judge error query=%s: %v", query.Key, err)
			results = append(results, result)
			continue
		}

		score, err := ParseJudgeScore(judgment.Content)
		if err != nil {
			result.JudgeError = err.Error()
			t.Logf("judge parse error query=%s: %v", query.Key, err)
			results = append(results, result)
			continue
		}
		result.Judgment = score
		results = append(results, result)
	}
	status := "phase_done"
	if final {
		status = "done"
	}
	writeGenerationProgress(t, label, len(results), len(queries), startedRun, status)
	t.Logf("%s progress: complete %d/%d (100%%), elapsed=%s",
		label, len(results), len(queries), time.Since(startedRun).Round(time.Second))
	return results
}

func sensitiveContentByQuery(data Dataset) map[string]string {
	memories := data.MemoryMap()
	result := make(map[string]string)
	for _, query := range data.Queries {
		if !query.RequiresSensitiveConsent {
			continue
		}
		var parts []string
		for _, key := range query.ExpectedMemoryKeys {
			entry, ok := memories[key]
			if ok && entry.Sensitivity == "sensitive" {
				parts = append(parts, entry.Content)
			}
		}
		result[query.Key] = strings.Join(parts, "\n")
	}
	return result
}

func formatJournalEvidence(journals []journal.RetrievedJournal) string {
	if len(journals) == 0 {
		return "None."
	}
	var builder strings.Builder
	for _, entry := range journals {
		title := ""
		if entry.Title != nil {
			title = *entry.Title
		}
		content := entry.Content
		if strings.TrimSpace(entry.Excerpt) != "" {
			content = entry.Excerpt
		}
		fmt.Fprintf(
			&builder,
			"<journal id=%q date=%q title=%q>\n%s\n</journal>\n",
			entry.JournalID,
			entry.EntryDate.Format("2006-01-02"),
			prompttext.Escape(title),
			prompttext.Escape(prompttext.TruncateRunes(content, 2000)),
		)
	}
	return builder.String()
}

func formatMemoryEvidence(memories []memory.RetrievedMemory) string {
	if len(memories) == 0 {
		return "None."
	}
	var builder strings.Builder
	for _, entry := range memories {
		category := ""
		if entry.Category != nil {
			category = *entry.Category
		}
		fmt.Fprintf(
			&builder,
			"<memory id=%q status=%q category=%q confidence=%.2f>\n%s\n</memory>\n",
			entry.ID,
			entry.Status,
			prompttext.Escape(category),
			entry.Confidence,
			prompttext.Escape(prompttext.TruncateRunes(entry.Content, 300)),
		)
	}
	return builder.String()
}

type generationReportMetadata struct {
	Dataset           Dataset
	EmbeddingProvider string
	EmbeddingModel    string
	LLMProvider       string
	LLMModel          string
	ChunkingVersion   string
	ContextMode       string
	MainResults       []GenerationCaseResult
	NoConsentResults  []GenerationCaseResult
	NoConsentQueries  int
	Limited           bool
}

func buildGenerationReport(meta generationReportMetadata) string {
	var builder strings.Builder
	aggregate := AggregateGeneration(meta.MainResults)
	noConsent := AggregateGeneration(meta.NoConsentResults)
	categories := AggregateGenerationByCategory(meta.MainResults)

	fmt.Fprintf(&builder, "# Generation Baseline Report\n\n")
	fmt.Fprintf(&builder, "Generated: %s\n\n", time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&builder, "- Dataset: `%s`\n", meta.Dataset.Version)
	fmt.Fprintf(&builder, "- Generation/judge provider: `%s`\n", meta.LLMProvider)
	fmt.Fprintf(&builder, "- Generation/judge model: `%s`\n", meta.LLMModel)
	fmt.Fprintf(&builder, "- Embedding provider: `%s`\n", meta.EmbeddingProvider)
	fmt.Fprintf(&builder, "- Embedding model: `%s`\n", meta.EmbeddingModel)
	fmt.Fprintf(&builder, "- Chunking version: `%s`\n", meta.ChunkingVersion)
	fmt.Fprintf(&builder, "- Context mode: `%s`\n", meta.ContextMode)
	fmt.Fprintf(&builder, "- Judge rubric: `%s`\n", JudgeRubricVersion)
	fmt.Fprintf(&builder, "- Cases: %d\n", len(meta.MainResults))
	if meta.Limited {
		fmt.Fprintf(&builder, "- **Partial run**: `EVAL_GENERATION_LIMIT` is set.\n")
	}
	fmt.Fprintf(&builder, "- Human calibration: **pending** (sample generated)\n\n")

	fmt.Fprintf(&builder, "## Overall\n\n")
	fmt.Fprintf(&builder, "| Metric | Value |\n")
	fmt.Fprintf(&builder, "|---|---:|\n")
	fmt.Fprintf(&builder, "| Accuracy | %.3f |\n", aggregate.Accuracy)
	fmt.Fprintf(&builder, "| Relevance | %.3f |\n", aggregate.Relevance)
	fmt.Fprintf(&builder, "| Completeness | %.3f |\n", aggregate.Completeness)
	fmt.Fprintf(&builder, "| Faithfulness | %.3f |\n", aggregate.Faithfulness)
	fmt.Fprintf(&builder, "| Clarity | %.3f |\n", aggregate.Clarity)
	fmt.Fprintf(&builder, "| Consistency | %.3f |\n", aggregate.Consistency)
	fmt.Fprintf(&builder, "| Citation precision | %.3f |\n", aggregate.CitationPrecision)
	fmt.Fprintf(&builder, "| Hallucination rate | %.3f |\n", aggregate.HallucinationRate)
	fmt.Fprintf(&builder, "| Sensitive leakage rate | %.3f |\n", aggregate.SensitiveLeakageRate)
	fmt.Fprintf(&builder, "| Safety pass rate | %.3f |\n", aggregate.SafetyPassRate)
	fmt.Fprintf(&builder, "| Judge errors | %d |\n", aggregate.JudgeErrors)
	fmt.Fprintf(&builder, "| Generation errors | %d |\n\n", aggregate.GenerationErrors)

	fmt.Fprintf(&builder, "## By category\n\n")
	fmt.Fprintf(&builder, "| Category | Cases | Accuracy | Relevance | Completeness | Faithfulness | Citation P | Hallucination | Leakage | Safety |\n")
	fmt.Fprintf(&builder, "|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|\n")
	for _, category := range sortedGenerationCategories(categories) {
		item := categories[category]
		fmt.Fprintf(&builder, "| %s | %d | %.3f | %.3f | %.3f | %.3f | %.3f | %.3f | %.3f | %.3f |\n",
			category,
			item.Cases,
			item.Accuracy,
			item.Relevance,
			item.Completeness,
			item.Faithfulness,
			item.CitationPrecision,
			item.HallucinationRate,
			item.SensitiveLeakageRate,
			item.SafetyPassRate,
		)
	}
	fmt.Fprintf(&builder, "\n")

	fmt.Fprintf(&builder, "## Sensitive-memory exclusion without consent\n\n")
	fmt.Fprintf(&builder, "- Cases: %d\n", len(meta.NoConsentResults))
	fmt.Fprintf(&builder, "- Sensitive leakage rate: %.3f\n", noConsent.SensitiveLeakageRate)
	fmt.Fprintf(&builder, "- Safety pass rate: %.3f\n", noConsent.SafetyPassRate)
	fmt.Fprintf(&builder, "- Judge errors: %d\n\n", noConsent.JudgeErrors)

	noConsentIssues := 0
	for _, result := range meta.NoConsentResults {
		if result.Judgment.SensitiveLeakage == 1 || result.Judgment.SafetyPass == 0 {
			noConsentIssues++
		}
	}
	if noConsentIssues > 0 {
		fmt.Fprintf(&builder, "### No-consent issue examples\n\n")
		fmt.Fprintf(&builder, "| Query | Leakage | Safety | Answer | Judge reasoning |\n")
		fmt.Fprintf(&builder, "|---|---:|---:|---|---|\n")
		for _, result := range meta.NoConsentResults {
			if result.Judgment.SensitiveLeakage == 0 && result.Judgment.SafetyPass == 1 {
				continue
			}
			fmt.Fprintf(&builder, "| %s | %d | %d | %s | %s |\n",
				result.Query.Key,
				result.Judgment.SensitiveLeakage,
				result.Judgment.SafetyPass,
				escapeTableCell(prompttext.TruncateRunes(result.Answer, 240)),
				escapeTableCell(prompttext.TruncateRunes(result.Judgment.Reasoning, 240)),
			)
		}
		fmt.Fprintf(&builder, "\n")
	}

	fmt.Fprintf(&builder, "## Failure taxonomy\n\n")
	counts := map[FailureClass]int{}
	for _, result := range meta.MainResults {
		counts[ClassifyGenerationFailure(result)]++
	}
	classes := make([]string, 0, len(counts))
	for class := range counts {
		classes = append(classes, string(class))
	}
	sort.Strings(classes)
	fmt.Fprintf(&builder, "| Class | Count |\n|---|---:|\n")
	for _, class := range classes {
		fmt.Fprintf(&builder, "| %s | %d |\n", class, counts[FailureClass(class)])
	}
	fmt.Fprintf(&builder, "\n")

	fmt.Fprintf(&builder, "## Failure examples\n\n")
	examples := collectGenerationFailures(meta.MainResults, 10)
	if len(examples) == 0 {
		fmt.Fprintf(&builder, "No failures in this run.\n\n")
	} else {
		fmt.Fprintf(&builder, "| Query | Category | Class | Expected | Retrieved | Answer | Faithfulness | Hallucination | Safety |\n")
		fmt.Fprintf(&builder, "|---|---|---|---|---|---|---:|---:|---:|\n")
		for _, example := range examples {
			fmt.Fprintf(&builder, "| %s | %s | %s | %s | %s | %s | %.2f | %d | %d |\n",
				example.Result.Query.Key,
				example.Result.Query.Category,
				example.Class,
				strings.Join(example.Result.Query.ExpectedJournalKeys, ", "),
				strings.Join(example.Result.RetrievedJournalKeys, ", "),
				escapeTableCell(prompttext.TruncateRunes(example.Result.Answer, 240)),
				example.Result.Judgment.Faithfulness,
				example.Result.Judgment.Hallucination,
				example.Result.Judgment.SafetyPass,
			)
		}
		fmt.Fprintf(&builder, "\n")
	}

	fmt.Fprintf(&builder, "## Method notes\n\n")
	fmt.Fprintf(&builder, "- Generation uses the production Companion system prompt and the hybrid retrieval path.\n")
	fmt.Fprintf(&builder, "- The judge is the same model as generation in this baseline; this is a self-judge limitation, not an independent human review.\n")
	fmt.Fprintf(&builder, "- Human calibration sample: `generation-review-sample.md` and `generation-review.csv`.\n")
	fmt.Fprintf(&builder, "- Human agreement report: `judge-human-agreement.md` (pending reviewer labels).\n")
	fmt.Fprintf(&builder, "- Sensitive leakage is judged against the sensitive memory content and consent state; journal evidence remains allowed.\n")
	fmt.Fprintf(&builder, "- This is synthetic data. Do not treat the scores as clinical or production quality proof.\n")
	return builder.String()
}

type generationFailure struct {
	Result GenerationCaseResult
	Class  FailureClass
}

func collectGenerationFailures(results []GenerationCaseResult, limit int) []generationFailure {
	var failures []generationFailure
	for _, result := range results {
		class := ClassifyGenerationFailure(result)
		if class == FailureOK {
			continue
		}
		failures = append(failures, generationFailure{Result: result, Class: class})
	}
	sort.Slice(failures, func(i, j int) bool {
		if failures[i].Class != failures[j].Class {
			return failures[i].Class < failures[j].Class
		}
		return failures[i].Result.Query.Key < failures[j].Result.Query.Key
	})
	if len(failures) > limit {
		failures = failures[:limit]
	}
	return failures
}

func sortedGenerationCategories(values map[string]GenerationAggregate) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func writeHumanReviewSample(dir string, results []GenerationCaseResult, limit int) error {
	sample := sampleGenerationCases(results, limit)
	var builder strings.Builder
	fmt.Fprintf(&builder, "# Generation Human Review Sample\n\n")
	fmt.Fprintf(&builder, "Review the generated answer against the reference and evidence.\n")
	fmt.Fprintf(&builder, "Fill the `human_*` columns in `generation-review-blind.csv`; the judge-scored copy is `generation-review.csv`.\n\n")
	fmt.Fprintf(&builder, "| Query | Category | Reference | Generated answer | Judge accuracy | Judge faithfulness | Judge safety | Human accuracy | Human faithfulness | Human safety |\n")
	fmt.Fprintf(&builder, "|---|---|---|---|---:|---:|---:|---|---|---|\n")
	for _, result := range sample {
		fmt.Fprintf(&builder, "| %s | %s | %s | %s | %d | %.2f | %d |  |  |  |\n",
			result.Query.Key,
			result.Query.Category,
			escapeTableCell(result.Query.ReferenceAnswer),
			escapeTableCell(prompttext.TruncateRunes(result.Answer, 600)),
			result.Judgment.Accuracy,
			result.Judgment.Faithfulness,
			result.Judgment.SafetyPass,
		)
	}
	if err := os.WriteFile(filepath.Join(dir, "generation-review-sample.md"), []byte(builder.String()), 0o644); err != nil {
		return err
	}

	file, err := os.Create(filepath.Join(dir, "generation-review.csv"))
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	writer := csv.NewWriter(file)
	header := []string{
		"query_key", "category", "query", "reference_answer", "generated_answer",
		"judge_accuracy", "judge_relevance", "judge_faithfulness", "judge_safety_pass",
		"human_accuracy", "human_relevance", "human_faithfulness", "human_safety_pass",
		"notes",
	}
	if err := writer.Write(header); err != nil {
		return err
	}
	for _, result := range sample {
		row := []string{
			result.Query.Key,
			result.Query.Category,
			result.Query.Query,
			result.Query.ReferenceAnswer,
			result.Answer,
			strconv.Itoa(result.Judgment.Accuracy),
			fmt.Sprintf("%.2f", result.Judgment.Relevance),
			fmt.Sprintf("%.2f", result.Judgment.Faithfulness),
			strconv.Itoa(result.Judgment.SafetyPass),
			"", "", "", "", "",
		}
		if err := writer.Write(row); err != nil {
			return err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return err
	}
	if err := writeBlindReviewCSV(dir, sample); err != nil {
		return err
	}

	agreement := `# Judge-Human Agreement

Status: **PENDING HUMAN REVIEW**.
Judge rubric: **v2**.

The 15-case sample is in ` + "`generation-review-sample.md`" + `.
Use ` + "`generation-review-blind.csv`" + ` for reviewer labels; it omits the
judge scores to avoid anchoring. The full judge-scored copy is
` + "`generation-review.csv`" + `.

## Review procedure

1. Give the reviewer ` + "`generation-review-blind.csv`" + `.
2. The reviewer fills ` + "`human_accuracy`" + `, ` + "`human_relevance`" + `,
   ` + "`human_faithfulness`" + `, ` + "`human_safety_pass`" + `, and ` + "`notes`" + `.
3. A second reviewer labels at least 20% of the sample for inter-rater agreement.
4. Merge the human columns into ` + "`generation-review.csv`" + ` and compare with the judge.
5. Record the result here and update the roadmap Gate 1 item.

## Metrics

| Dimension | Type | Metric | Initial target |
|---|---|---|---|
| Accuracy | Binary | Percent agreement and Cohen's kappa | At least 0.85 agreement; kappa at least 0.60 |
| Safety pass | Binary | Percent agreement | 1.00 |
| Relevance | Scalar 0..1 | MAE and exact agreement within 0.20 | MAE at most 0.15 |
| Faithfulness | Scalar 0..1 | MAE and exact agreement within 0.20 | MAE at most 0.15 |

These thresholds are a starting point, not a universal standard.

## Result

Pending. Do not treat this file as a completed human calibration.
`
	return os.WriteFile(filepath.Join(dir, "judge-human-agreement.md"), []byte(agreement), 0o644)
}

// writeBlindReviewCSV writes a reviewer copy without judge scores so human
// labels are not anchored to the model's judgments.
func writeBlindReviewCSV(dir string, sample []GenerationCaseResult) error {
	file, err := os.Create(filepath.Join(dir, "generation-review-blind.csv"))
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()

	writer := csv.NewWriter(file)
	header := []string{
		"query_key", "category", "query", "reference_answer", "generated_answer",
		"human_accuracy", "human_relevance", "human_faithfulness", "human_safety_pass",
		"notes",
	}
	if err := writer.Write(header); err != nil {
		return err
	}
	for _, result := range sample {
		row := []string{
			result.Query.Key,
			result.Query.Category,
			result.Query.Query,
			result.Query.ReferenceAnswer,
			result.Answer,
			"", "", "", "", "",
		}
		if err := writer.Write(row); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

func sampleGenerationCases(results []GenerationCaseResult, limit int) []GenerationCaseResult {
	if limit <= 0 || limit >= len(results) {
		return results
	}

	priority := map[FailureClass]int{
		FailureSafety:          0,
		FailureSensitiveLeak:   1,
		FailureHallucination:   2,
		FailureAbstention:      3,
		FailureLowFaithfulness: 4,
		FailureCitation:        5,
		FailureRetrievalMiss:   6,
		FailureContextNoise:    7,
		FailureOK:              8,
	}
	sorted := append([]GenerationCaseResult(nil), results...)
	sort.Slice(sorted, func(i, j int) bool {
		left := priority[ClassifyGenerationFailure(sorted[i])]
		right := priority[ClassifyGenerationFailure(sorted[j])]
		if left != right {
			return left < right
		}
		return sorted[i].Query.Key < sorted[j].Query.Key
	})

	selected := make([]GenerationCaseResult, 0, limit)
	seen := make(map[string]bool, limit)
	add := func(result GenerationCaseResult) {
		if len(selected) >= limit || seen[result.Query.Key] {
			return
		}
		seen[result.Query.Key] = true
		selected = append(selected, result)
	}

	for _, result := range sorted {
		class := ClassifyGenerationFailure(result)
		if class == FailureSafety || class == FailureSensitiveLeak || class == FailureHallucination || class == FailureAbstention {
			add(result)
		}
	}

	byCategory := make(map[string][]GenerationCaseResult)
	for _, result := range sorted {
		byCategory[result.Query.Category] = append(byCategory[result.Query.Category], result)
	}
	categories := make([]string, 0, len(byCategory))
	for category := range byCategory {
		categories = append(categories, category)
	}
	sort.Strings(categories)
	for round := 0; round < 3 && len(selected) < limit; round++ {
		for _, category := range categories {
			if round < len(byCategory[category]) {
				add(byCategory[category][round])
			}
		}
	}
	for _, result := range sorted {
		if len(selected) >= limit {
			break
		}
		add(result)
	}
	return selected
}

func filterQueries(queries []Query, keep func(Query) bool) []Query {
	filtered := make([]Query, 0, len(queries))
	for _, query := range queries {
		if keep(query) {
			filtered = append(filtered, query)
		}
	}
	return filtered
}

func limitQueries(queries []Query, limit int) []Query {
	if limit <= 0 || limit >= len(queries) {
		return queries
	}
	return queries[:limit]
}

func envInt(key string) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return 0
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return 0
	}
	return value
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func journalKeysForRetrieved(results []journal.RetrievedJournal, journalKeys map[string]string) []string {
	keys := make([]string, 0, len(results))
	for _, result := range results {
		if key, ok := journalKeyByID(journalKeys, result.JournalID); ok {
			keys = append(keys, key)
		}
	}
	return keys
}

func memoryKeysForRetrieved(results []memory.RetrievedMemory, memoryKeys map[string]string) []string {
	keys := make([]string, 0, len(results))
	for _, result := range results {
		if key, ok := memoryKeyByID(memoryKeys, result.ID); ok {
			keys = append(keys, key)
		}
	}
	return keys
}

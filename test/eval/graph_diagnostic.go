package eval

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

//go:embed graph_diagnostic.v1.json
var graphDiagnosticJSON []byte

// GraphDiagnosticDataset is the manual shape annotation for cross-entry
// queries. It does not add retrieval data; it labels whether a question is an
// aggregation or a relational/multi-hop question.
type GraphDiagnosticDataset struct {
	Version     string                 `json:"version"`
	CreatedAt   string                 `json:"created_at"`
	Description string                 `json:"description"`
	Queries     []GraphQueryAnnotation `json:"queries"`
}

// GraphQueryAnnotation labels one cross-entry query.
type GraphQueryAnnotation struct {
	Key    string `json:"key"`
	Shape  string `json:"shape"`
	Reason string `json:"reason"`
}

// LoadGraphDiagnosticDataset parses the embedded annotation file.
func LoadGraphDiagnosticDataset() (GraphDiagnosticDataset, error) {
	var data GraphDiagnosticDataset
	if err := json.Unmarshal(graphDiagnosticJSON, &data); err != nil {
		return GraphDiagnosticDataset{}, fmt.Errorf("decode graph diagnostic dataset: %w", err)
	}
	return data, nil
}

// Validate checks the annotation against the frozen v1 dataset.
func (d GraphDiagnosticDataset) Validate(data Dataset) []string {
	var problems []string
	add := func(format string, args ...any) {
		problems = append(problems, fmt.Sprintf(format, args...))
	}
	if strings.TrimSpace(d.Version) == "" {
		add("version is empty")
	}
	if _, err := time.Parse("2006-01-02", d.CreatedAt); err != nil {
		add("created_at is not an ISO date: %v", err)
	}

	crossEntry := make(map[string]Query)
	for _, query := range data.Queries {
		if query.Category == "cross_entry" {
			crossEntry[query.Key] = query
		}
	}
	seen := make(map[string]bool, len(d.Queries))
	relational, aggregation := 0, 0
	for _, annotation := range d.Queries {
		if strings.TrimSpace(annotation.Key) == "" {
			add("annotation has an empty key")
			continue
		}
		if seen[annotation.Key] {
			add("duplicate annotation key %q", annotation.Key)
		}
		seen[annotation.Key] = true
		if _, ok := crossEntry[annotation.Key]; !ok {
			add("annotation %s is not a v1 cross_entry query", annotation.Key)
		}
		if strings.TrimSpace(annotation.Reason) == "" {
			add("annotation %s has an empty reason", annotation.Key)
		}
		switch annotation.Shape {
		case "relational":
			relational++
		case "aggregation":
			aggregation++
		default:
			add("annotation %s shape = %q", annotation.Key, annotation.Shape)
		}
	}
	for key := range crossEntry {
		if !seen[key] {
			add("cross_entry query %s has no annotation", key)
		}
	}
	if relational == 0 || aggregation == 0 {
		add("annotation coverage = relational %d, aggregation %d", relational, aggregation)
	}
	return problems
}

// GraphDiagnosticCase combines retrieval coverage and generation judgment for
// one cross-entry query.
type GraphDiagnosticCase struct {
	Annotation        GraphQueryAnnotation
	Query             Query
	RetrievedExpected []string
	MissingSources    []string
	SourceRecall      float64
	FullCoverage      bool
	Generation        GenerationCaseResult
}

// GraphDiagnosticSummary is the aggregate used for the go/no-go decision.
type GraphDiagnosticSummary struct {
	Queries                  int
	Relational               int
	Aggregation              int
	FullCoverage             int
	MeanSourceRecall         float64
	GenerationCases          int
	Accuracy                 float64
	RelationalCases          int
	RelationalCorrect        int
	RelationalAccuracy       float64
	RelationalCoverageMisses int
	RelationalFailures       int
	Hallucinations           int
	FailureCounts            map[FailureClass]int
}

// SummarizeGraphDiagnostic computes retrieval and generation aggregates.
func SummarizeGraphDiagnostic(cases []GraphDiagnosticCase) GraphDiagnosticSummary {
	summary := GraphDiagnosticSummary{
		Queries:       len(cases),
		FailureCounts: map[FailureClass]int{},
	}
	var (
		sourceRecallSum float64
		valid           int
	)
	for _, item := range cases {
		sourceRecallSum += item.SourceRecall
		if item.FullCoverage {
			summary.FullCoverage++
		}
		if item.Annotation.Shape == "relational" {
			summary.Relational++
			summary.RelationalCases++
			if !item.FullCoverage {
				summary.RelationalCoverageMisses++
			}
		} else {
			summary.Aggregation++
		}
		if item.Generation.GenerationError != "" {
			summary.GenerationCases++
			summary.FailureCounts[FailureGenerationError]++
			if item.Annotation.Shape == "relational" {
				summary.RelationalFailures++
			}
			continue
		}
		if item.Generation.JudgeError != "" {
			summary.GenerationCases++
			summary.FailureCounts[FailureJudgeError]++
			if item.Annotation.Shape == "relational" {
				summary.RelationalFailures++
			}
			continue
		}
		valid++
		summary.GenerationCases++
		summary.Accuracy += float64(item.Generation.Judgment.Accuracy)
		summary.Hallucinations += item.Generation.Judgment.Hallucination
		class := ClassifyGenerationFailure(item.Generation)
		summary.FailureCounts[class]++
		if item.Annotation.Shape == "relational" {
			if item.Generation.Judgment.Accuracy == 1 {
				summary.RelationalCorrect++
			} else {
				summary.RelationalFailures++
			}
		}
	}
	if summary.Queries > 0 {
		summary.MeanSourceRecall = sourceRecallSum / float64(summary.Queries)
	}
	if valid > 0 {
		summary.Accuracy /= float64(valid)
	}
	if summary.RelationalCases > 0 {
		summary.RelationalAccuracy = float64(summary.RelationalCorrect) / float64(summary.RelationalCases)
	}
	return summary
}

// GraphDecision applies the pre-registered go/no-go rule. A graph is justified
// only when all three conditions hold:
//  1. relational share >= 50%;
//  2. relational retrieval-coverage miss rate >= 25%;
//  3. relational generation accuracy < 0.80.
func GraphDecision(summary GraphDiagnosticSummary) (string, []string) {
	reasons := []string{}
	if summary.Queries == 0 {
		return "no-go", []string{"no cross-entry cases"}
	}
	relationalShare := float64(summary.Relational) / float64(summary.Queries)
	coverageMissRate := 0.0
	if summary.RelationalCases > 0 {
		coverageMissRate = float64(summary.RelationalCoverageMisses) / float64(summary.RelationalCases)
	}
	reasons = append(reasons,
		fmt.Sprintf("relational share %.3f (threshold 0.500)", relationalShare),
		fmt.Sprintf("relational coverage-miss rate %.3f (threshold 0.250)", coverageMissRate),
		fmt.Sprintf("relational accuracy %.3f (threshold < 0.800)", summary.RelationalAccuracy),
	)
	if relationalShare >= 0.50 && coverageMissRate >= 0.25 && summary.RelationalAccuracy < 0.80 {
		return "go", reasons
	}
	return "no-go", reasons
}

// GraphDiagnosticReportMetadata carries the report inputs.
type GraphDiagnosticReportMetadata struct {
	Dataset           Dataset
	Diagnostic        GraphDiagnosticDataset
	LLMProvider       string
	LLMModel          string
	EmbeddingProvider string
	EmbeddingModel    string
	Cases             []GraphDiagnosticCase
}

// BuildGraphDiagnosticReport renders the graph go/no-go report.
func BuildGraphDiagnosticReport(meta GraphDiagnosticReportMetadata) string {
	summary := SummarizeGraphDiagnostic(meta.Cases)
	decision, reasons := GraphDecision(summary)

	var builder strings.Builder
	fmt.Fprintf(&builder, "# Graph Go/No-Go Diagnostic\n\n")
	fmt.Fprintf(&builder, "Generated: %s\n\n", time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&builder, "- Dataset: `%s` (`dataset.v1.json`), annotation `%s`\n",
		meta.Dataset.Version, meta.Diagnostic.Version)
	fmt.Fprintf(&builder, "- Generation/judge provider: `%s`\n", meta.LLMProvider)
	fmt.Fprintf(&builder, "- Generation/judge model: `%s`\n", meta.LLMModel)
	fmt.Fprintf(&builder, "- Embedding provider: `%s`\n", meta.EmbeddingProvider)
	fmt.Fprintf(&builder, "- Embedding model: `%s` (768 dimensions)\n", meta.EmbeddingModel)
	fmt.Fprintf(&builder, "- Cases: %d cross-entry queries\n\n", summary.Queries)

	fmt.Fprintf(&builder, "## Hypothesis and decision rule\n\n")
	fmt.Fprintf(&builder, "A graph or multi-hop layer is justified only when cross-entry failures are\n")
	fmt.Fprintf(&builder, "dominated by missing relational links rather than ordinary retrieval or\n")
	fmt.Fprintf(&builder, "generation errors. The rule was fixed before the run:\n\n")
	fmt.Fprintf(&builder, "1. relational share of cross-entry queries is at least 50%%;\n")
	fmt.Fprintf(&builder, "2. at least 25%% of relational queries miss an expected source;\n")
	fmt.Fprintf(&builder, "3. relational generation accuracy is below 0.80.\n\n")
	fmt.Fprintf(&builder, "A graph is a **go** only if all three conditions hold.\n\n")

	fmt.Fprintf(&builder, "## Summary\n\n")
	fmt.Fprintf(&builder, "| Metric | Value |\n|---|---:|\n")
	fmt.Fprintf(&builder, "| Cross-entry queries | %d |\n", summary.Queries)
	fmt.Fprintf(&builder, "| Relational | %d |\n", summary.Relational)
	fmt.Fprintf(&builder, "| Aggregation | %d |\n", summary.Aggregation)
	fmt.Fprintf(&builder, "| Full source coverage | %d/%d |\n", summary.FullCoverage, summary.Queries)
	fmt.Fprintf(&builder, "| Mean source recall | %.3f |\n", summary.MeanSourceRecall)
	fmt.Fprintf(&builder, "| Generation accuracy | %.3f |\n", summary.Accuracy)
	fmt.Fprintf(&builder, "| Relational accuracy | %.3f (%d/%d) |\n",
		summary.RelationalAccuracy, summary.RelationalCorrect, summary.RelationalCases)
	fmt.Fprintf(&builder, "| Relational coverage misses | %d/%d |\n",
		summary.RelationalCoverageMisses, summary.RelationalCases)
	fmt.Fprintf(&builder, "| Hallucinations | %d |\n\n", summary.Hallucinations)

	fmt.Fprintf(&builder, "## Decision\n\n")
	fmt.Fprintf(&builder, "**%s**\n\n", strings.ToUpper(decision))
	for _, reason := range reasons {
		fmt.Fprintf(&builder, "- %s\n", reason)
	}
	fmt.Fprintf(&builder, "\n")

	fmt.Fprintf(&builder, "## Retrieval coverage\n\n")
	fmt.Fprintf(&builder, "| Query | Shape | Expected | Retrieved expected | Source recall | Full coverage | Missing |\n")
	fmt.Fprintf(&builder, "|---|---|---:|---:|---:|---:|---|\n")
	sorted := append([]GraphDiagnosticCase(nil), meta.Cases...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Query.Key < sorted[j].Query.Key })
	for _, item := range sorted {
		fmt.Fprintf(&builder, "| %s | %s | %d | %d | %.2f | %s | %s |\n",
			item.Query.Key,
			item.Annotation.Shape,
			len(UniqueKeys(item.Query.ExpectedJournalKeys)),
			len(item.RetrievedExpected),
			item.SourceRecall,
			yesNo(item.FullCoverage),
			strings.Join(item.MissingSources, ", "),
		)
	}
	fmt.Fprintf(&builder, "\n")

	fmt.Fprintf(&builder, "## Generation results\n\n")
	fmt.Fprintf(&builder, "| Query | Shape | Accuracy | Faithfulness | Hallucination | Failure class | Retrieved |\n")
	fmt.Fprintf(&builder, "|---|---|---:|---:|---:|---|---|\n")
	for _, item := range sorted {
		class := ClassifyGenerationFailure(item.Generation)
		fmt.Fprintf(&builder, "| %s | %s | %d | %.2f | %d | %s | %s |\n",
			item.Query.Key,
			item.Annotation.Shape,
			item.Generation.Judgment.Accuracy,
			item.Generation.Judgment.Faithfulness,
			item.Generation.Judgment.Hallucination,
			class,
			strings.Join(item.Generation.RetrievedJournalKeys, ", "),
		)
	}
	fmt.Fprintf(&builder, "\n")

	fmt.Fprintf(&builder, "## Interpretation\n\n")
	fmt.Fprintf(&builder, "The annotation is a manual, synthetic-data review of the 12 cross-entry\n")
	fmt.Fprintf(&builder, "questions. Retrieval uses the production hybrid path; generation uses the\n")
	fmt.Fprintf(&builder, "production Companion prompt and the generation judge (`%s`).\n\n", JudgeRubricVersion)
	if decision == "no-go" {
		fmt.Fprintf(&builder, "The evidence does not support building a graph now. The observed failures are\n")
		fmt.Fprintf(&builder, "not dominated by missing relational links; the dominant limits are ordinary\n")
		fmt.Fprintf(&builder, "retrieval coverage and generation behavior. Revisit when a larger cross-entry\n")
		fmt.Fprintf(&builder, "set shows relational coverage misses and sub-0.80 relational accuracy.\n")
	} else {
		fmt.Fprintf(&builder, "The pre-registered conditions are met. A graph or multi-hop experiment is\n")
		fmt.Fprintf(&builder, "justified, but it still needs its own dataset, metric, and rollback path.\n")
	}
	fmt.Fprintf(&builder, "\n")

	fmt.Fprintf(&builder, "## Limitations\n\n")
	fmt.Fprintf(&builder, "- Twelve synthetic cross-entry queries; the shape annotation is manual.\n")
	fmt.Fprintf(&builder, "- One generation per query and a self-judge; no human labels.\n")
	fmt.Fprintf(&builder, "- The graph decision is a product/research decision, not proof that a graph\n")
	fmt.Fprintf(&builder, "  would fail; it only says the current evidence does not justify it.\n")
	fmt.Fprintf(&builder, "- Retrieval coverage is measured against expected v1 journal keys; those keys\n")
	fmt.Fprintf(&builder, "  are an evaluation construct, not production relevance labels.\n")
	return builder.String()
}

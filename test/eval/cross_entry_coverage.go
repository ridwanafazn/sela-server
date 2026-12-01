package eval

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

//go:embed cross_entry_addendum.v1.json
var crossEntryAddendumJSON []byte

// CrossEntryAddendum is an additive cross-entry query set over frozen v1
// journals. It does not modify dataset.v1.json.
type CrossEntryAddendum struct {
	Version     string              `json:"version"`
	CreatedAt   string              `json:"created_at"`
	Description string              `json:"description"`
	Splits      map[string][]string `json:"splits"`
	Queries     []Query             `json:"queries"`
}

// LoadCrossEntryAddendum parses the embedded addendum.
func LoadCrossEntryAddendum() (CrossEntryAddendum, error) {
	var addendum CrossEntryAddendum
	if err := json.Unmarshal(crossEntryAddendumJSON, &addendum); err != nil {
		return CrossEntryAddendum{}, fmt.Errorf("decode cross-entry addendum: %w", err)
	}
	return addendum, nil
}

// Validate checks the addendum against the frozen base dataset.
func (a CrossEntryAddendum) Validate(base Dataset) []string {
	var problems []string
	add := func(format string, args ...any) {
		problems = append(problems, fmt.Sprintf(format, args...))
	}
	if strings.TrimSpace(a.Version) == "" {
		add("version is empty")
	}
	if _, err := time.Parse("2006-01-02", a.CreatedAt); err != nil {
		add("created_at is not an ISO date: %v", err)
	}
	if len(a.Queries) < 8 {
		add("queries = %d, want at least 8", len(a.Queries))
	}

	baseJournals := base.JournalMap()
	seen := make(map[string]bool, len(a.Queries))
	languages := map[string]int{}
	for _, query := range a.Queries {
		if strings.TrimSpace(query.Key) == "" {
			add("query has an empty key")
			continue
		}
		if seen[query.Key] {
			add("duplicate query key %q", query.Key)
		}
		seen[query.Key] = true
		if query.Category != "cross_entry" {
			add("query %s category = %q, want cross_entry", query.Key, query.Category)
		}
		if query.Language != "id" && query.Language != "en" {
			add("query %s language = %q", query.Key, query.Language)
		}
		languages[query.Language]++
		if !query.Answerable {
			add("query %s is not answerable", query.Key)
		}
		if query.RequiresSensitiveConsent {
			add("query %s requires sensitive consent; addendum avoids sensitive cases", query.Key)
		}
		if strings.TrimSpace(query.Query) == "" || strings.TrimSpace(query.ReferenceAnswer) == "" {
			add("query %s has empty text or reference answer", query.Key)
		}
		if len(query.ExpectedJournalKeys) < 2 {
			add("query %s has %d expected journals, want at least 2", query.Key, len(query.ExpectedJournalKeys))
		}
		for _, key := range UniqueKeys(query.ExpectedJournalKeys) {
			if _, ok := baseJournals[key]; !ok {
				add("query %s references unknown journal %s", query.Key, key)
			}
		}
	}
	if languages["id"] == 0 || languages["en"] == 0 {
		add("language coverage = %+v, want both id and en", languages)
	}

	splitQueries := map[string]string{}
	for split, keys := range a.Splits {
		if split != "dev" && split != "test" {
			add("unknown split %q", split)
		}
		for _, key := range keys {
			if !seen[key] {
				add("split %s references unknown query %s", split, key)
			}
			if previous, ok := splitQueries[key]; ok {
				add("query %s appears in splits %s and %s", key, previous, split)
			}
			splitQueries[key] = split
		}
	}
	for _, query := range a.Queries {
		if _, ok := splitQueries[query.Key]; !ok {
			add("query %s has no dev/test split", query.Key)
		}
	}
	if len(a.Splits["dev"]) == 0 || len(a.Splits["test"]) == 0 {
		add("dev/test splits must both be non-empty")
	}
	return problems
}

// CrossEntryCase is one retrieval result at one depth.
type CrossEntryCase struct {
	Query             Query
	Split             string
	Depth             int
	Retrieved         []string
	RetrievedExpected []string
	MissingExpected   []string
	SourceRecall      float64
	SourcePrecision   float64
	FullCoverage      bool
}

// CrossEntryCoverage is an aggregate for one split and depth.
type CrossEntryCoverage struct {
	Split         string
	Depth         int
	Cases         int
	FullCoverage  int
	MeanRecall    float64
	MeanPrecision float64
	MeanReturned  float64
}

// SummarizeCrossEntryCoverage groups cases by split and depth.
func SummarizeCrossEntryCoverage(cases []CrossEntryCase) []CrossEntryCoverage {
	type key struct {
		split string
		depth int
	}
	grouped := map[key][]CrossEntryCase{}
	for _, item := range cases {
		grouped[key{item.Split, item.Depth}] = append(grouped[key{item.Split, item.Depth}], item)
	}
	summaries := make([]CrossEntryCoverage, 0, len(grouped))
	for group, items := range grouped {
		summary := CrossEntryCoverage{Split: group.split, Depth: group.depth, Cases: len(items)}
		for _, item := range items {
			if item.FullCoverage {
				summary.FullCoverage++
			}
			summary.MeanRecall += item.SourceRecall
			summary.MeanPrecision += item.SourcePrecision
			summary.MeanReturned += float64(len(item.Retrieved))
		}
		if len(items) > 0 {
			denominator := float64(len(items))
			summary.MeanRecall /= denominator
			summary.MeanPrecision /= denominator
			summary.MeanReturned /= denominator
		}
		summaries = append(summaries, summary)
	}
	sort.Slice(summaries, func(i, j int) bool {
		if summaries[i].Split != summaries[j].Split {
			return summaries[i].Split < summaries[j].Split
		}
		return summaries[i].Depth < summaries[j].Depth
	})
	return summaries
}

// CrossEntryCoverageReportMetadata carries report inputs.
type CrossEntryCoverageReportMetadata struct {
	Base              Dataset
	Addendum          CrossEntryAddendum
	EmbeddingProvider string
	EmbeddingModel    string
	Cases             []CrossEntryCase
}

// BuildCrossEntryCoverageReport renders the depth/coverage report.
func BuildCrossEntryCoverageReport(meta CrossEntryCoverageReportMetadata) string {
	summaries := SummarizeCrossEntryCoverage(meta.Cases)

	var builder strings.Builder
	fmt.Fprintf(&builder, "# Cross-Entry Coverage Report\n\n")
	fmt.Fprintf(&builder, "Generated: %s\n\n", time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&builder, "- Base dataset: `%s` (`dataset.v1.json`)\n", meta.Base.Version)
	fmt.Fprintf(&builder, "- Addendum: `%s` (`cross_entry_addendum.v1.json`)\n", meta.Addendum.Version)
	fmt.Fprintf(&builder, "- Embedding provider: `%s`\n", meta.EmbeddingProvider)
	fmt.Fprintf(&builder, "- Embedding model: `%s` (768 dimensions)\n", meta.EmbeddingModel)
	fmt.Fprintf(&builder, "- Total queries: %d (legacy v1 + addendum dev/test)\n\n",
		countCrossEntryQueries(meta.Cases))

	fmt.Fprintf(&builder, "## Method\n\n")
	fmt.Fprintf(&builder, "The harness seeds the frozen v1 journals and runs the production hybrid retrieval\n")
	fmt.Fprintf(&builder, "at depths 8, 12, 16, and 20. It measures expected-source recall, source precision\n")
	fmt.Fprintf(&builder, "(retrieved expected / returned), and full coverage. No LLM is called.\n\n")
	fmt.Fprintf(&builder, "- `legacy_v1`: the 12 original cross-entry queries.\n")
	fmt.Fprintf(&builder, "- `dev`: 8 additive queries used to choose a fix.\n")
	fmt.Fprintf(&builder, "- `test`: 8 held-out additive queries used to verify the fix.\n\n")

	fmt.Fprintf(&builder, "## Summary\n\n")
	fmt.Fprintf(&builder, "| Split | Depth | Cases | Full coverage | Mean recall | Mean precision | Mean returned |\n")
	fmt.Fprintf(&builder, "|---|---:|---:|---:|---:|---:|---:|\n")
	for _, summary := range summaries {
		fmt.Fprintf(&builder, "| %s | %d | %d | %d | %.3f | %.3f | %.1f |\n",
			summary.Split, summary.Depth, summary.Cases, summary.FullCoverage,
			summary.MeanRecall, summary.MeanPrecision, summary.MeanReturned)
	}
	fmt.Fprintf(&builder, "\n")

	fmt.Fprintf(&builder, "## Per-query coverage\n\n")
	fmt.Fprintf(&builder, "| Query | Split | Depth | Expected | Retrieved expected | Missing | Recall | Full |\n")
	fmt.Fprintf(&builder, "|---|---|---:|---:|---:|---|---:|---|\n")
	sorted := append([]CrossEntryCase(nil), meta.Cases...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Split != sorted[j].Split {
			return sorted[i].Split < sorted[j].Split
		}
		if sorted[i].Depth != sorted[j].Depth {
			return sorted[i].Depth < sorted[j].Depth
		}
		return sorted[i].Query.Key < sorted[j].Query.Key
	})
	for _, item := range sorted {
		fmt.Fprintf(&builder, "| %s | %s | %d | %d | %d | %s | %.2f | %s |\n",
			item.Query.Key, item.Split, item.Depth,
			len(UniqueKeys(item.Query.ExpectedJournalKeys)),
			len(item.RetrievedExpected),
			strings.Join(item.MissingExpected, ", "),
			item.SourceRecall,
			yesNo(item.FullCoverage),
		)
	}
	fmt.Fprintf(&builder, "\n")

	fmt.Fprintf(&builder, "## Limitations\n\n")
	fmt.Fprintf(&builder, "- Synthetic additive queries over synthetic journals; manual expected keys.\n")
	fmt.Fprintf(&builder, "- Coverage is not answer quality; generation is evaluated separately.\n")
	fmt.Fprintf(&builder, "- The dev split is used to choose a retrieval change; the test split is the\n")
	fmt.Fprintf(&builder, "  held-out check. Do not tune on the test split.\n")
	return builder.String()
}

func countCrossEntryQueries(cases []CrossEntryCase) int {
	seen := map[string]bool{}
	for _, item := range cases {
		seen[item.Query.Key] = true
	}
	return len(seen)
}

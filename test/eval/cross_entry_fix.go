package eval

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ridwanafazn/sela-server/internal/shared/prompttext"
)

// CrossEntryFixCondition names the retrieval-depth condition.
type CrossEntryFixCondition string

const (
	CrossEntryFixBaseline  CrossEntryFixCondition = "baseline_8"
	CrossEntryFixSynthesis CrossEntryFixCondition = "synthesis_12"
)

// CrossEntryFixCase is one generation and judgment in the depth A/B.
type CrossEntryFixCase struct {
	Query             Query
	Split             string
	Condition         CrossEntryFixCondition
	Synthesis         bool
	Retrieved         []string
	RetrievedExpected []string
	MissingExpected   []string
	SourceRecall      float64
	FullCoverage      bool
	ContextTokens     int
	Answer            string
	Judgment          JudgeScore
	GenerationError   string
	JudgeError        string
}

// CrossEntryFixAggregate summarizes one split and condition.
type CrossEntryFixAggregate struct {
	Split             string
	Condition         CrossEntryFixCondition
	Cases             int
	Accuracy          float64
	Faithfulness      float64
	HallucinationRate float64
	FullCoverage      int
	MeanSources       float64
	MeanContextTokens float64
	GenerationErrors  int
	JudgeErrors       int
}

// SummarizeCrossEntryFix aggregates the A/B by split and condition.
func SummarizeCrossEntryFix(cases []CrossEntryFixCase) []CrossEntryFixAggregate {
	type key struct {
		split     string
		condition CrossEntryFixCondition
	}
	grouped := map[key][]CrossEntryFixCase{}
	for _, item := range cases {
		grouped[key{item.Split, item.Condition}] = append(grouped[key{item.Split, item.Condition}], item)
	}
	summaries := make([]CrossEntryFixAggregate, 0, len(grouped))
	for group, items := range grouped {
		summary := CrossEntryFixAggregate{
			Split:     group.split,
			Condition: group.condition,
			Cases:     len(items),
		}
		var valid int
		for _, item := range items {
			summary.MeanSources += float64(len(item.Retrieved))
			summary.MeanContextTokens += float64(item.ContextTokens)
			if item.FullCoverage {
				summary.FullCoverage++
			}
			if item.GenerationError != "" {
				summary.GenerationErrors++
				continue
			}
			if item.JudgeError != "" {
				summary.JudgeErrors++
				continue
			}
			valid++
			summary.Accuracy += float64(item.Judgment.Accuracy)
			summary.Faithfulness += item.Judgment.Faithfulness
			summary.HallucinationRate += float64(item.Judgment.Hallucination)
		}
		if len(items) > 0 {
			summary.MeanSources /= float64(len(items))
			summary.MeanContextTokens /= float64(len(items))
		}
		if valid > 0 {
			denominator := float64(valid)
			summary.Accuracy /= denominator
			summary.Faithfulness /= denominator
			summary.HallucinationRate /= denominator
		}
		summaries = append(summaries, summary)
	}
	sort.Slice(summaries, func(i, j int) bool {
		if summaries[i].Split != summaries[j].Split {
			return summaries[i].Split < summaries[j].Split
		}
		return summaries[i].Condition < summaries[j].Condition
	})
	return summaries
}

// CrossEntryFixDecision applies the adoption rule on the held-out test split.
func CrossEntryFixDecision(cases []CrossEntryFixCase) (string, []string) {
	baseline := aggregateFor(cases, "test", CrossEntryFixBaseline)
	candidate := aggregateFor(cases, "test", CrossEntryFixSynthesis)
	reasons := []string{
		fmt.Sprintf("test accuracy %.3f -> %.3f", baseline.Accuracy, candidate.Accuracy),
		fmt.Sprintf("test hallucination %.3f -> %.3f", baseline.HallucinationRate, candidate.HallucinationRate),
		fmt.Sprintf("test full coverage %d/%d -> %d/%d", baseline.FullCoverage, baseline.Cases, candidate.FullCoverage, candidate.Cases),
	}
	if candidate.Accuracy >= baseline.Accuracy &&
		candidate.HallucinationRate <= baseline.HallucinationRate &&
		candidate.FullCoverage >= baseline.FullCoverage {
		return "adopt", reasons
	}
	return "reject", reasons
}

func aggregateFor(cases []CrossEntryFixCase, split string, condition CrossEntryFixCondition) CrossEntryFixAggregate {
	for _, summary := range SummarizeCrossEntryFix(cases) {
		if summary.Split == split && summary.Condition == condition {
			return summary
		}
	}
	return CrossEntryFixAggregate{Split: split, Condition: condition}
}

// CrossEntryFixReportMetadata carries the report inputs.
type CrossEntryFixReportMetadata struct {
	Base           Dataset
	Addendum       CrossEntryAddendum
	LLMProvider    string
	LLMModel       string
	EmbeddingModel string
	Cases          []CrossEntryFixCase
}

// BuildCrossEntryFixReport renders the 8-vs-20 A/B report.
func BuildCrossEntryFixReport(meta CrossEntryFixReportMetadata) string {
	summaries := SummarizeCrossEntryFix(meta.Cases)
	decision, reasons := CrossEntryFixDecision(meta.Cases)

	var builder strings.Builder
	fmt.Fprintf(&builder, "# Cross-Entry Retrieval Depth A/B (8 vs 12)\n\n")
	fmt.Fprintf(&builder, "Generated: %s\n\n", time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&builder, "- Base dataset: `%s`\n", meta.Base.Version)
	fmt.Fprintf(&builder, "- Addendum: `%s` (`cross_entry_addendum.v1.json`)\n", meta.Addendum.Version)
	fmt.Fprintf(&builder, "- Generation/judge provider: `%s`\n", meta.LLMProvider)
	fmt.Fprintf(&builder, "- Generation/judge model: `%s`\n", meta.LLMModel)
	fmt.Fprintf(&builder, "- Embedding model: `%s` (768 dimensions)\n\n", meta.EmbeddingModel)

	fmt.Fprintf(&builder, "## Method\n\n")
	fmt.Fprintf(&builder, "Baseline uses journal depth 8. The candidate uses production synthesis\n")
	fmt.Fprintf(&builder, "detection and depth 12 only when `IsSynthesisQuery` matches; memory depth is\n")
	fmt.Fprintf(&builder, "unchanged. Both arms use the production Companion prompt and judge `%s`.\n\n", JudgeRubricVersion)
	fmt.Fprintf(&builder, "Adoption rule on the held-out test split: candidate accuracy must not drop,\n")
	fmt.Fprintf(&builder, "hallucination must not rise, and full coverage must not fall.\n\n")

	fmt.Fprintf(&builder, "## Summary\n\n")
	fmt.Fprintf(&builder, "| Split | Condition | Cases | Accuracy | Faithfulness | Hallucination | Full coverage | Mean sources | Mean context tokens |\n")
	fmt.Fprintf(&builder, "|---|---|---:|---:|---:|---:|---:|---:|---:|\n")
	for _, summary := range summaries {
		fmt.Fprintf(&builder, "| %s | %s | %d | %.3f | %.3f | %.3f | %d/%d | %.1f | %.0f |\n",
			summary.Split, summary.Condition, summary.Cases,
			summary.Accuracy, summary.Faithfulness, summary.HallucinationRate,
			summary.FullCoverage, summary.Cases, summary.MeanSources, summary.MeanContextTokens)
	}
	fmt.Fprintf(&builder, "\n")

	fmt.Fprintf(&builder, "## Decision\n\n")
	fmt.Fprintf(&builder, "**%s**\n\n", strings.ToUpper(decision))
	for _, reason := range reasons {
		fmt.Fprintf(&builder, "- %s\n", reason)
	}
	fmt.Fprintf(&builder, "\n")

	fmt.Fprintf(&builder, "## Per-query results\n\n")
	fmt.Fprintf(&builder, "| Query | Split | Condition | Synthesis | Expected | Retrieved expected | Accuracy | Faithfulness | Hallucination | Sources | Answer |\n")
	fmt.Fprintf(&builder, "|---|---|---|---:|---:|---:|---:|---:|---:|---:|---|\n")
	sorted := append([]CrossEntryFixCase(nil), meta.Cases...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Split != sorted[j].Split {
			return sorted[i].Split < sorted[j].Split
		}
		if sorted[i].Query.Key != sorted[j].Query.Key {
			return sorted[i].Query.Key < sorted[j].Query.Key
		}
		return sorted[i].Condition < sorted[j].Condition
	})
	for _, item := range sorted {
		answer := item.Answer
		if item.GenerationError != "" {
			answer = "ERROR: " + item.GenerationError
		}
		if item.JudgeError != "" {
			answer = "JUDGE ERROR: " + item.JudgeError
		}
		fmt.Fprintf(&builder, "| %s | %s | %s | %s | %d | %d | %d | %.2f | %d | %d | %s |\n",
			item.Query.Key, item.Split, item.Condition, yesNo(item.Synthesis),
			len(UniqueKeys(item.Query.ExpectedJournalKeys)), len(item.RetrievedExpected),
			item.Judgment.Accuracy, item.Judgment.Faithfulness, item.Judgment.Hallucination,
			len(item.Retrieved), escapeLongConversationTableCell(prompttext.TruncateRunes(answer, 220)))
	}
	fmt.Fprintf(&builder, "\n")

	fmt.Fprintf(&builder, "## Limitations\n\n")
	fmt.Fprintf(&builder, "- One generation per query and a self-judge; no human labels.\n")
	fmt.Fprintf(&builder, "- The addendum is synthetic and references frozen v1 journals.\n")
	fmt.Fprintf(&builder, "- Q052 is included as the motivating legacy case; the decision is based on the\n")
	fmt.Fprintf(&builder, "  held-out test split, not on Q052 alone.\n")
	return builder.String()
}

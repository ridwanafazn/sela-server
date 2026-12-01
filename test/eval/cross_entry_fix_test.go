package eval

import (
	"strings"
	"testing"
)

func TestCrossEntryFixDecision(t *testing.T) {
	cases := []CrossEntryFixCase{
		{Split: "test", Condition: CrossEntryFixBaseline, Judgment: JudgeScore{Accuracy: 0, Faithfulness: 1}},
		{Split: "test", Condition: CrossEntryFixBaseline, Judgment: JudgeScore{Accuracy: 1, Faithfulness: 1}},
		{Split: "test", Condition: CrossEntryFixSynthesis, Judgment: JudgeScore{Accuracy: 1, Faithfulness: 1, Hallucination: 0}},
		{Split: "test", Condition: CrossEntryFixSynthesis, Judgment: JudgeScore{Accuracy: 1, Faithfulness: 1, Hallucination: 0}},
	}
	if decision, _ := CrossEntryFixDecision(cases); decision != "adopt" {
		t.Errorf("decision = %s, want adopt", decision)
	}

	rejected := append([]CrossEntryFixCase(nil), cases...)
	rejected[2].Judgment.Accuracy = 0
	rejected[3].Judgment.Accuracy = 0
	if decision, _ := CrossEntryFixDecision(rejected); decision != "reject" {
		t.Errorf("decision = %s, want reject", decision)
	}

	hallucinated := append([]CrossEntryFixCase(nil), cases...)
	hallucinated[2].Judgment.Hallucination = 1
	if decision, _ := CrossEntryFixDecision(hallucinated); decision != "reject" {
		t.Errorf("decision = %s, want reject when hallucination rises", decision)
	}
}

func TestCrossEntryFixSummary(t *testing.T) {
	cases := []CrossEntryFixCase{
		{Split: "test", Condition: CrossEntryFixBaseline, Judgment: JudgeScore{Accuracy: 0, Faithfulness: 0.5}, Retrieved: []string{"a"}, ContextTokens: 100},
		{Split: "test", Condition: CrossEntryFixBaseline, Judgment: JudgeScore{Accuracy: 1, Faithfulness: 1}, Retrieved: []string{"a", "b"}, ContextTokens: 200, FullCoverage: true},
		{Split: "test", Condition: CrossEntryFixSynthesis, Judgment: JudgeScore{Accuracy: 1, Faithfulness: 1}, Retrieved: []string{"a", "b", "c"}, ContextTokens: 300, FullCoverage: true},
	}
	summaries := SummarizeCrossEntryFix(cases)
	if len(summaries) != 2 {
		t.Fatalf("summaries = %d, want 2", len(summaries))
	}
	var candidate CrossEntryFixAggregate
	for _, summary := range summaries {
		if summary.Condition == CrossEntryFixSynthesis {
			candidate = summary
		}
	}
	if candidate.Accuracy != 1 || candidate.FullCoverage != 1 || candidate.MeanSources != 3 || candidate.MeanContextTokens != 300 {
		t.Errorf("candidate summary = %+v", candidate)
	}
}

func TestBuildCrossEntryFixReport(t *testing.T) {
	base, err := Load()
	if err != nil {
		t.Fatalf("load base: %v", err)
	}
	addendum, err := LoadCrossEntryAddendum()
	if err != nil {
		t.Fatalf("load addendum: %v", err)
	}
	report := BuildCrossEntryFixReport(CrossEntryFixReportMetadata{
		Base:           base,
		Addendum:       addendum,
		LLMProvider:    "fake",
		LLMModel:       "scripted",
		EmbeddingModel: "fake-embedding-768",
		Cases: []CrossEntryFixCase{
			{Query: addendum.Queries[0], Split: "test", Condition: CrossEntryFixBaseline, Judgment: JudgeScore{Accuracy: 0}},
			{Query: addendum.Queries[0], Split: "test", Condition: CrossEntryFixSynthesis, Judgment: JudgeScore{Accuracy: 1}, FullCoverage: true},
		},
	})
	for _, want := range []string{
		"# Cross-Entry Retrieval Depth A/B",
		"**ADOPT**",
		"test accuracy 0.000 -> 1.000",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("report is missing %q", want)
		}
	}
}

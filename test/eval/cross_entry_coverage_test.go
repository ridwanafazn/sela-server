package eval

import (
	"strings"
	"testing"
)

func TestCrossEntryAddendum(t *testing.T) {
	base, err := Load()
	if err != nil {
		t.Fatalf("load base: %v", err)
	}
	addendum, err := LoadCrossEntryAddendum()
	if err != nil {
		t.Fatalf("load addendum: %v", err)
	}
	if problems := addendum.Validate(base); len(problems) > 0 {
		t.Fatalf("addendum validation failed: %s", strings.Join(problems, "; "))
	}
	if len(addendum.Queries) != 16 {
		t.Errorf("queries = %d, want 16", len(addendum.Queries))
	}
	if len(addendum.Splits["dev"]) != 8 || len(addendum.Splits["test"]) != 8 {
		t.Errorf("splits = dev %d, test %d; want 8 and 8",
			len(addendum.Splits["dev"]), len(addendum.Splits["test"]))
	}
	keys := map[string]bool{}
	for _, query := range addendum.Queries {
		if keys[query.Key] {
			t.Errorf("duplicate query key %s", query.Key)
		}
		keys[query.Key] = true
		if len(query.ExpectedJournalKeys) < 2 {
			t.Errorf("%s expected journals = %d, want >= 2", query.Key, len(query.ExpectedJournalKeys))
		}
	}
}

func TestCrossEntryCoverageSummary(t *testing.T) {
	cases := []CrossEntryCase{
		{Split: "dev", Depth: 8, SourceRecall: 0.5, SourcePrecision: 0.25, Retrieved: []string{"a", "b"}},
		{Split: "dev", Depth: 8, SourceRecall: 1.0, SourcePrecision: 0.5, FullCoverage: true, Retrieved: []string{"a", "b"}},
		{Split: "test", Depth: 12, SourceRecall: 0.0, SourcePrecision: 0.0, Retrieved: []string{"x", "y"}},
	}
	summaries := SummarizeCrossEntryCoverage(cases)
	if len(summaries) != 2 {
		t.Fatalf("summaries = %d, want 2", len(summaries))
	}
	var dev CrossEntryCoverage
	for _, summary := range summaries {
		if summary.Split == "dev" {
			dev = summary
		}
	}
	if dev.Cases != 2 || dev.FullCoverage != 1 || dev.MeanRecall != 0.75 || dev.MeanPrecision != 0.375 {
		t.Errorf("dev summary = %+v", dev)
	}
}

func TestBuildCrossEntryCoverageReport(t *testing.T) {
	base, err := Load()
	if err != nil {
		t.Fatalf("load base: %v", err)
	}
	addendum, err := LoadCrossEntryAddendum()
	if err != nil {
		t.Fatalf("load addendum: %v", err)
	}
	report := BuildCrossEntryCoverageReport(CrossEntryCoverageReportMetadata{
		Base:              base,
		Addendum:          addendum,
		EmbeddingProvider: "fake",
		EmbeddingModel:    "fake-embedding-768",
		Cases: []CrossEntryCase{
			{Query: addendum.Queries[0], Split: "dev", Depth: 8, SourceRecall: 1, SourcePrecision: 0.5, FullCoverage: true},
		},
	})
	for _, want := range []string{
		"# Cross-Entry Coverage Report",
		"| dev | 8 | 1 | 1 | 1.000 | 0.500 |",
		"legacy_v1",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("report is missing %q", want)
		}
	}
}

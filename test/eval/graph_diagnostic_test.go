package eval

import (
	"strings"
	"testing"
)

func TestGraphDiagnosticDataset(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatalf("load dataset: %v", err)
	}
	diagnostic, err := LoadGraphDiagnosticDataset()
	if err != nil {
		t.Fatalf("load annotation: %v", err)
	}
	if problems := diagnostic.Validate(data); len(problems) > 0 {
		t.Fatalf("annotation validation failed: %s", strings.Join(problems, "; "))
	}

	relational, aggregation := 0, 0
	for _, annotation := range diagnostic.Queries {
		switch annotation.Shape {
		case "relational":
			relational++
		case "aggregation":
			aggregation++
		}
	}
	if relational != 8 || aggregation != 4 {
		t.Errorf("shape counts = relational %d, aggregation %d; want 8 and 4", relational, aggregation)
	}
}

func TestGraphDecision(t *testing.T) {
	goSummary := GraphDiagnosticSummary{
		Queries:                  12,
		Relational:               8,
		RelationalCases:          8,
		RelationalCoverageMisses: 3,
		RelationalCorrect:        6,
		RelationalAccuracy:       0.75,
	}
	if decision, _ := GraphDecision(goSummary); decision != "go" {
		t.Errorf("decision = %s, want go", decision)
	}

	highAccuracy := goSummary
	highAccuracy.RelationalCorrect = 8
	highAccuracy.RelationalAccuracy = 1.0
	if decision, _ := GraphDecision(highAccuracy); decision != "no-go" {
		t.Errorf("decision = %s, want no-go when relational accuracy is high", decision)
	}

	lowCoverageMiss := goSummary
	lowCoverageMiss.RelationalCoverageMisses = 1
	if decision, _ := GraphDecision(lowCoverageMiss); decision != "no-go" {
		t.Errorf("decision = %s, want no-go when coverage misses are rare", decision)
	}

	lowRelationalShare := goSummary
	lowRelationalShare.Relational = 4
	lowRelationalShare.RelationalCases = 8
	if decision, _ := GraphDecision(lowRelationalShare); decision != "no-go" {
		t.Errorf("decision = %s, want no-go when relational share is low", decision)
	}
}

func TestGraphDiagnosticReportContainsDecision(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatalf("load dataset: %v", err)
	}
	diagnostic, err := LoadGraphDiagnosticDataset()
	if err != nil {
		t.Fatalf("load annotation: %v", err)
	}
	report := BuildGraphDiagnosticReport(GraphDiagnosticReportMetadata{
		Dataset:           data,
		Diagnostic:        diagnostic,
		LLMProvider:       "fake",
		LLMModel:          "scripted",
		EmbeddingProvider: "fake",
		EmbeddingModel:    "fake-embedding-768",
		Cases:             nil,
	})
	for _, want := range []string{
		"# Graph Go/No-Go Diagnostic",
		"**NO-GO**",
		"no cross-entry cases",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("report is missing %q", want)
		}
	}
}

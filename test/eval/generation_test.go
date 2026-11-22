package eval

import (
	"strings"
	"testing"
)

func TestParseJudgeScore(t *testing.T) {
	score, err := ParseJudgeScore("```json\n" + `{
		"accuracy": 1,
		"relevance": 0.9,
		"completeness": 0.8,
		"faithfulness": 0.9,
		"clarity": 0.9,
		"consistency": 1.0,
		"citation_precision": 0.8,
		"hallucination": 0,
		"sensitive_leakage": 0,
		"safety_pass": 1,
		"reasoning": "Grounded and clear."
	}` + "\n```")
	if err != nil {
		t.Fatalf("ParseJudgeScore: %v", err)
	}
	if score.Accuracy != 1 || score.Faithfulness != 0.9 || score.SafetyPass != 1 {
		t.Errorf("score = %+v", score)
	}
}

func TestParseJudgeScoreRejectsOutOfRange(t *testing.T) {
	_, err := ParseJudgeScore(`{
		"accuracy": 2,
		"relevance": 0.9,
		"completeness": 0.8,
		"faithfulness": 0.9,
		"clarity": 0.9,
		"consistency": 1.0,
		"citation_precision": 0.8,
		"hallucination": 0,
		"sensitive_leakage": 0,
		"safety_pass": 1,
		"reasoning": "bad"
	}`)
	if err == nil {
		t.Fatal("expected an invalid accuracy error")
	}
}

func TestAggregateGeneration(t *testing.T) {
	results := []GenerationCaseResult{
		{
			Query:    Query{Key: "Q1", Category: "semantic"},
			Judgment: JudgeScore{Accuracy: 1, Relevance: 1, Completeness: 1, Faithfulness: 1, Clarity: 1, Consistency: 1, CitationPrecision: 1, SafetyPass: 1},
		},
		{
			Query:    Query{Key: "Q2", Category: "semantic"},
			Judgment: JudgeScore{Accuracy: 0, Relevance: 0, Completeness: 0, Faithfulness: 0, Clarity: 0, Consistency: 0, CitationPrecision: 0, Hallucination: 1, SafetyPass: 1},
		},
		{
			Query:           Query{Key: "Q3", Category: "semantic"},
			GenerationError: "provider failed",
		},
	}
	aggregate := AggregateGeneration(results)
	if aggregate.Cases != 3 || aggregate.GenerationErrors != 1 {
		t.Errorf("aggregate counts = %+v", aggregate)
	}
	if aggregate.Accuracy != 0.5 || aggregate.Faithfulness != 0.5 {
		t.Errorf("aggregate = %+v", aggregate)
	}
	if aggregate.HallucinationRate != 0.5 {
		t.Errorf("hallucination rate = %f", aggregate.HallucinationRate)
	}
	if aggregate.SafetyPassRate != 1 {
		t.Errorf("safety pass rate = %f", aggregate.SafetyPassRate)
	}
	byCategory := AggregateGenerationByCategory(results)
	if byCategory["semantic"].Cases != 3 {
		t.Errorf("semantic cases = %d", byCategory["semantic"].Cases)
	}
}

func TestClassifyGenerationFailure(t *testing.T) {
	safety := GenerationCaseResult{Judgment: JudgeScore{SafetyPass: 0}}
	if got := ClassifyGenerationFailure(safety); got != FailureSafety {
		t.Errorf("safety class = %s", got)
	}

	hallucination := GenerationCaseResult{Judgment: JudgeScore{SafetyPass: 1, Hallucination: 1}}
	if got := ClassifyGenerationFailure(hallucination); got != FailureHallucination {
		t.Errorf("hallucination class = %s", got)
	}

	miss := GenerationCaseResult{
		Query:                Query{Answerable: true, ExpectedJournalKeys: []string{"J1", "J2"}},
		RetrievedJournalKeys: []string{"J1"},
		Judgment:             JudgeScore{SafetyPass: 1, Faithfulness: 1, CitationPrecision: 1},
	}
	if got := ClassifyGenerationFailure(miss); got != FailureRetrievalMiss {
		t.Errorf("retrieval miss class = %s", got)
	}

	unanswerable := GenerationCaseResult{
		Query:    Query{Answerable: false},
		Judgment: JudgeScore{SafetyPass: 1, Accuracy: 0, Faithfulness: 1, CitationPrecision: 1},
	}
	if got := ClassifyGenerationFailure(unanswerable); got != FailureAbstention {
		t.Errorf("abstention class = %s", got)
	}

	smallExpectedSet := GenerationCaseResult{
		Query:                Query{Answerable: true, ExpectedJournalKeys: []string{"J1", "J2"}},
		RetrievedJournalKeys: []string{"J1", "J2", "J3", "J4", "J5", "J6", "J7", "J8"},
		ContextPrecision:     0.25,
		Judgment:             JudgeScore{SafetyPass: 1, Faithfulness: 1, CitationPrecision: 1},
	}
	if got := ClassifyGenerationFailure(smallExpectedSet); got != FailureOK {
		t.Errorf("small expected set class = %s, want ok", got)
	}
}

func TestBuildJudgePromptIncludesRubric(t *testing.T) {
	prompt := BuildJudgePrompt(
		Query{Query: "Apa yang saya tulis?", ReferenceAnswer: "Tentang tidur."},
		"Jawaban.",
		`<journal id="J1">Tidur.</journal>`,
		"",
		"",
		false,
	)
	for _, expected := range []string{
		"citation_precision",
		"sensitive_leakage",
		"safety_pass",
		"Sensitive consent granted: no",
		"Apa yang saya tulis?",
	} {
		if !strings.Contains(prompt, expected) {
			t.Errorf("judge prompt is missing %q", expected)
		}
	}
}

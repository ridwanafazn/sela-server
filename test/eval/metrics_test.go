package eval

import (
	"math"
	"testing"
	"time"
)

func TestAggregateResults(t *testing.T) {
	results := []RetrievalCaseResult{
		{
			Query: Query{
				Key:                 "Q1",
				Category:            "semantic",
				ExpectedJournalKeys: []string{"a", "b"},
			},
			Retrieved: []string{"x", "a", "b"},
			Latency:   10 * time.Millisecond,
		},
		{
			Query: Query{
				Key:                 "Q2",
				Category:            "lexical",
				ExpectedJournalKeys: []string{"c"},
			},
			Retrieved: []string{"d"},
			Latency:   20 * time.Millisecond,
		},
		{
			Query: Query{
				Key:                 "Q3",
				Category:            "unanswerable",
				ExpectedJournalKeys: []string{},
			},
			Retrieved: []string{"z"},
			Latency:   30 * time.Millisecond,
		},
	}

	aggregate := AggregateResults(results, ExpectedJournalKeys)
	if aggregate.Queries != 3 || aggregate.Answerable != 2 || aggregate.Unanswerable != 1 {
		t.Fatalf("counts = %+v", aggregate)
	}
	if !almostEqual(aggregate.RecallAt5, 0.5) {
		t.Errorf("Recall@5 = %f, want 0.5", aggregate.RecallAt5)
	}
	if !almostEqual(aggregate.RecallAt8, 0.5) {
		t.Errorf("Recall@8 = %f, want 0.5", aggregate.RecallAt8)
	}
	if !almostEqual(aggregate.MRRAt10, 0.25) {
		t.Errorf("MRR@10 = %f, want 0.25", aggregate.MRRAt10)
	}

	ideal := 1 + 1/math.Log2(3)
	dcg := 1/math.Log2(3) + 1/math.Log2(4)
	wantNDCG := (dcg / ideal) / 2
	if !almostEqual(aggregate.NDCGAt8, wantNDCG) {
		t.Errorf("NDCG@8 = %f, want %f", aggregate.NDCGAt8, wantNDCG)
	}
	if !almostEqual(aggregate.ContextPrecisionAt8, (2.0/3.0)/2) {
		t.Errorf("ContextPrecision@8 = %f", aggregate.ContextPrecisionAt8)
	}
	if !almostEqual(aggregate.ContextRecallAt8, 0.5) {
		t.Errorf("ContextRecall@8 = %f, want 0.5", aggregate.ContextRecallAt8)
	}
	if !almostEqual(aggregate.UnanswerableFalsePositiveRate, 1) {
		t.Errorf("UnanswerableFalsePositiveRate = %f, want 1", aggregate.UnanswerableFalsePositiveRate)
	}
	if aggregate.AverageLatency != 20*time.Millisecond {
		t.Errorf("AverageLatency = %s, want 20ms", aggregate.AverageLatency)
	}
	if aggregate.P95Latency != 30*time.Millisecond {
		t.Errorf("P95Latency = %s, want 30ms", aggregate.P95Latency)
	}

	byCategory := AggregateByCategory(results, ExpectedJournalKeys)
	if byCategory["semantic"].RecallAt5 != 1 {
		t.Errorf("semantic Recall@5 = %f, want 1", byCategory["semantic"].RecallAt5)
	}
	if byCategory["lexical"].RecallAt5 != 0 {
		t.Errorf("lexical Recall@5 = %f, want 0", byCategory["lexical"].RecallAt5)
	}
}

func TestFilterToExpectedMemory(t *testing.T) {
	results := []RetrievalCaseResult{
		{Query: Query{Key: "Q1", ExpectedMemoryKeys: []string{"M1"}}},
		{Query: Query{Key: "Q2", ExpectedMemoryKeys: nil}},
		{Query: Query{Key: "Q3", ExpectedMemoryKeys: []string{"M2"}}},
	}
	filtered := FilterToExpected(results, ExpectedMemoryKeys)
	if len(filtered) != 2 {
		t.Fatalf("filtered = %d, want 2", len(filtered))
	}
}

func almostEqual(left, right float64) bool {
	return math.Abs(left-right) < 1e-9
}

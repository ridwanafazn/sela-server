package eval

import (
	"math"
	"sort"
	"time"
)

// RetrievalCaseResult is one query's retrieved keys and latency.
type RetrievalCaseResult struct {
	Query     Query
	Retrieved []string
	Latency   time.Duration
}

// Aggregate is a metric summary for one retrieval method.
type Aggregate struct {
	Queries                       int
	Answerable                    int
	Unanswerable                  int
	RecallAt5                     float64
	RecallAt8                     float64
	MRRAt10                       float64
	NDCGAt8                       float64
	ContextPrecisionAt8           float64
	ContextRecallAt8              float64
	EmptyRate                     float64
	UnanswerableFalsePositiveRate float64
	AverageLatency                time.Duration
	P95Latency                    time.Duration
}

// ExpectedKeySelector returns the expected keys relevant to a method.
type ExpectedKeySelector func(Query) []string

// ExpectedJournalKeys selects journal expectations.
func ExpectedJournalKeys(q Query) []string {
	return q.ExpectedJournalKeys
}

// ExpectedMemoryKeys selects memory expectations.
func ExpectedMemoryKeys(q Query) []string {
	return q.ExpectedMemoryKeys
}

// FilterToExpected removes cases that have no expectation for the selected
// method. It is used for memory metrics, where many journal-only queries have
// no memory expectation.
func FilterToExpected(results []RetrievalCaseResult, expected ExpectedKeySelector) []RetrievalCaseResult {
	filtered := make([]RetrievalCaseResult, 0, len(results))
	for _, result := range results {
		if len(UniqueKeys(expected(result.Query))) > 0 {
			filtered = append(filtered, result)
		}
	}
	return filtered
}

// AggregateResults computes micro-averaged metrics over the supplied cases.
func AggregateResults(results []RetrievalCaseResult, expected ExpectedKeySelector) Aggregate {
	var aggregate Aggregate
	aggregate.Queries = len(results)

	var (
		recall5Sum float64
		recall8Sum float64
		mrrSum     float64
		ndcgSum    float64
		precision8 float64
		recall8Ctx float64
		emptyCount int
		falsePos   int
		latencies  []time.Duration
	)

	for _, result := range results {
		latencies = append(latencies, result.Latency)
		expectedKeys := UniqueKeys(expected(result.Query))
		retrieved := UniqueKeys(result.Retrieved)

		if len(expectedKeys) == 0 {
			aggregate.Unanswerable++
			if len(retrieved) > 0 {
				falsePos++
			}
			continue
		}

		aggregate.Answerable++
		if len(retrieved) == 0 {
			emptyCount++
		}
		recall5Sum += recallAtK(retrieved, expectedKeys, 5)
		recall8Sum += recallAtK(retrieved, expectedKeys, 8)
		mrrSum += reciprocalRankAtK(retrieved, expectedKeys, 10)
		ndcgSum += ndcgAtK(retrieved, expectedKeys, 8)
		precision8 += contextPrecisionAtK(retrieved, expectedKeys, 8)
		recall8Ctx += recallAtK(retrieved, expectedKeys, 8)
	}

	if aggregate.Answerable > 0 {
		denominator := float64(aggregate.Answerable)
		aggregate.RecallAt5 = recall5Sum / denominator
		aggregate.RecallAt8 = recall8Sum / denominator
		aggregate.MRRAt10 = mrrSum / denominator
		aggregate.NDCGAt8 = ndcgSum / denominator
		aggregate.ContextPrecisionAt8 = precision8 / denominator
		aggregate.ContextRecallAt8 = recall8Ctx / denominator
		aggregate.EmptyRate = float64(emptyCount) / denominator
	}
	if aggregate.Unanswerable > 0 {
		aggregate.UnanswerableFalsePositiveRate = float64(falsePos) / float64(aggregate.Unanswerable)
	}

	aggregate.AverageLatency = averageDuration(latencies)
	aggregate.P95Latency = percentileDuration(latencies, 0.95)
	return aggregate
}

// AggregateByCategory computes one aggregate per query category.
func AggregateByCategory(results []RetrievalCaseResult, expected ExpectedKeySelector) map[string]Aggregate {
	grouped := make(map[string][]RetrievalCaseResult)
	for _, result := range results {
		grouped[result.Query.Category] = append(grouped[result.Query.Category], result)
	}
	aggregates := make(map[string]Aggregate, len(grouped))
	for category, items := range grouped {
		aggregates[category] = AggregateResults(items, expected)
	}
	return aggregates
}

func recallAtK(retrieved, expected []string, k int) float64 {
	if len(expected) == 0 || k <= 0 {
		return 0
	}
	limit := minInt(k, len(retrieved))
	matches := 0
	for index := 0; index < limit; index++ {
		if contains(expected, retrieved[index]) {
			matches++
		}
	}
	return float64(matches) / float64(len(expected))
}

func reciprocalRankAtK(retrieved, expected []string, k int) float64 {
	limit := minInt(k, len(retrieved))
	for index := 0; index < limit; index++ {
		if contains(expected, retrieved[index]) {
			return 1 / float64(index+1)
		}
	}
	return 0
}

func ndcgAtK(retrieved, expected []string, k int) float64 {
	if len(expected) == 0 || k <= 0 {
		return 0
	}
	idealCount := minInt(k, len(expected))
	ideal := 0.0
	for index := 0; index < idealCount; index++ {
		ideal += 1 / math.Log2(float64(index+2))
	}
	if ideal == 0 {
		return 0
	}

	actual := 0.0
	limit := minInt(k, len(retrieved))
	for index := 0; index < limit; index++ {
		if contains(expected, retrieved[index]) {
			actual += 1 / math.Log2(float64(index+2))
		}
	}
	return actual / ideal
}

func contextPrecisionAtK(retrieved, expected []string, k int) float64 {
	limit := minInt(k, len(retrieved))
	if limit == 0 {
		return 0
	}
	matches := 0
	for index := 0; index < limit; index++ {
		if contains(expected, retrieved[index]) {
			matches++
		}
	}
	return float64(matches) / float64(limit)
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func averageDuration(values []time.Duration) time.Duration {
	if len(values) == 0 {
		return 0
	}
	var total time.Duration
	for _, value := range values {
		total += value
	}
	return total / time.Duration(len(values))
}

func percentileDuration(values []time.Duration, percentile float64) time.Duration {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]time.Duration(nil), values...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	index := int(math.Ceil(percentile*float64(len(sorted)))) - 1
	if index < 0 {
		index = 0
	}
	if index >= len(sorted) {
		index = len(sorted) - 1
	}
	return sorted[index]
}

func minInt(left, right int) int {
	if left < right {
		return left
	}
	return right
}

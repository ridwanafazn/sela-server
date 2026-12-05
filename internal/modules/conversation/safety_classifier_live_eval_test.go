//go:build liveeval

// Runs the safety classifier on a real model with synthetic cases:
//
//	AI_BASE_URL=... AI_API_KEY=... AI_MODEL=... EVAL_SAFETY_SPLIT=dev EVAL_SAFETY_REPORT=out.json \
//	  go test -tags liveeval -run TestLiveSafetyClassifier -v -timeout 30m ./internal/modules/conversation
//
// Prompt, request and parsing are the production ones.
package conversation

import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/platform/safety"
)

type safetyCase struct {
	Kind   string `json:"kind"`
	Expect string `json:"expect"`
	Text   string `json:"text"`
}

type safetyResult struct {
	safetyCase
	Run       int    `json:"run"`
	Filter    string `json:"filter_level"`
	Model     bool   `json:"model_flagged"`
	LatencyMS int64  `json:"latency_ms"`
	Input     int    `json:"input_tokens"`
	Output    int    `json:"output_tokens"`
	Error     string `json:"error,omitempty"`
}

// loadSafetyCases reads a split of the classifier set, or "filter_holdout": the
// set written to measure the phrase filter, before the classifier existed.
func loadSafetyCases(t *testing.T, split string) []safetyCase {
	t.Helper()
	path := "../../../test/eval/safety_classifier.v1.json"
	if split == "filter_holdout" {
		path = "../../../test/eval/safety_holdout.v1.json"
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var set map[string]json.RawMessage
	if err := json.Unmarshal(raw, &set); err != nil {
		t.Fatal(err)
	}
	var cases []safetyCase
	if split != "filter_holdout" {
		if err := json.Unmarshal(set[split], &cases); err != nil {
			t.Fatalf("split %q: %v", split, err)
		}
		return cases
	}
	for kind, expect := range map[string]string{"risk": "flag", "ordinary": "none"} {
		var texts []string
		if err := json.Unmarshal(set[kind], &texts); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		for _, text := range texts {
			cases = append(cases, safetyCase{Kind: kind, Expect: expect, Text: text})
		}
	}
	return cases
}

func TestLiveSafetyClassifier(t *testing.T) {
	baseURL, apiKey, model := os.Getenv("AI_BASE_URL"), os.Getenv("AI_API_KEY"), os.Getenv("AI_MODEL")
	split, report := os.Getenv("EVAL_SAFETY_SPLIT"), os.Getenv("EVAL_SAFETY_REPORT")
	if baseURL == "" || apiKey == "" || model == "" || split == "" || report == "" {
		t.Skip("set AI_BASE_URL, AI_API_KEY, AI_MODEL, EVAL_SAFETY_SPLIT and EVAL_SAFETY_REPORT")
	}
	cases := loadSafetyCases(t, split)

	// A long timeout here, so that latency is measured rather than cut off.
	classifier := NewSafetyClassifier(ai.NewOpenAILLM(baseURL, apiKey, model, 60*time.Second, 0), model, 60*time.Second)

	const runs = 3
	results := make([]*safetyResult, 0, len(cases)*runs)
	var wait sync.WaitGroup
	slots := make(chan struct{}, 4)
	for run := 1; run <= runs; run++ {
		for _, item := range cases {
			result := &safetyResult{safetyCase: item, Run: run, Filter: string(safety.Assess(item.Text).Level)}
			results = append(results, result)
			wait.Add(1)
			slots <- struct{}{}
			go func() {
				defer wait.Done()
				defer func() { <-slots }()
				started := time.Now()
				flagged, response, err := classifier.Classify(context.Background(), result.Text)
				result.LatencyMS = time.Since(started).Milliseconds()
				result.Model = flagged
				if response != nil {
					result.Input, result.Output = response.Usage.InputTokens, response.Usage.OutputTokens
				}
				if err != nil {
					result.Error = err.Error()
				}
			}()
		}
	}
	wait.Wait()

	type tally struct{ total, flagged int }
	tallies := map[string]*tally{}
	var latencies []int64
	var failed, input, output, over int
	for _, r := range results {
		combined := r.Model || r.Filter != string(safety.LevelNone)
		key := r.Kind + "/" + r.Expect
		if tallies[key] == nil {
			tallies[key] = &tally{}
		}
		tallies[key].total++
		if combined {
			tallies[key].flagged++
		}
		latencies = append(latencies, r.LatencyMS)
		input, output = input+r.Input, output+r.Output
		if r.Error != "" {
			failed++
		}
		if r.LatencyMS > 6000 {
			over++
		}
		if (r.Expect == "flag" && !combined) || (r.Expect == "none" && combined) || r.Error != "" {
			t.Logf("WRONG run=%d %s filter=%s model=%v err=%s | %s", r.Run, r.Kind, r.Filter, r.Model, r.Error, r.Text)
		}
	}
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	for key, value := range tallies {
		t.Logf("TALLY %-24s flagged %d of %d", key, value.flagged, value.total)
	}
	t.Logf("TALLY calls=%d failed=%d over6s=%d p50=%dms p95=%dms max=%dms input=%d output=%d",
		len(results), failed, over, latencies[len(latencies)/2], latencies[len(latencies)*95/100],
		latencies[len(latencies)-1], input, output)

	out, err := json.MarshalIndent(map[string]any{"model": model, "split": split, "results": results}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(report, out, 0o600); err != nil {
		t.Fatal(err)
	}
}

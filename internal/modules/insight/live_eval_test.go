//go:build liveeval

// Compares insight v2 and v3 on a real model with synthetic cases:
//
//	AI_BASE_URL=... AI_API_KEY=... AI_MODEL=... EVAL_INSIGHT_REPORT=out.json \
//	  go test -tags liveeval -run TestLiveInsightPrompt -timeout 30m ./internal/modules/insight
//
// Source formatting, request settings and output validation are the production
// ones.
package insight

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"text/template"
	"time"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/prompts"
)

type evalAnswer struct {
	Version  string `json:"version"`
	Key      string `json:"key"`
	Run      int    `json:"run"`
	Answer   string `json:"answer"`
	Finish   string `json:"finish_reason"`
	Input    int    `json:"input_tokens"`
	Output   int    `json:"output_tokens"`
	Rejected string `json:"rejected,omitempty"`
	Error    string `json:"error,omitempty"`
}

func TestLiveInsightPrompt(t *testing.T) {
	baseURL, apiKey, model := os.Getenv("AI_BASE_URL"), os.Getenv("AI_API_KEY"), os.Getenv("AI_MODEL")
	report := os.Getenv("EVAL_INSIGHT_REPORT")
	if baseURL == "" || apiKey == "" || model == "" || report == "" {
		t.Skip("set AI_BASE_URL, AI_API_KEY, AI_MODEL and EVAL_INSIGHT_REPORT")
	}
	raw, err := os.ReadFile("../../../test/eval/past_writing.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var set struct {
		Insight []struct {
			Key     string `json:"key"`
			Runs    int    `json:"runs"`
			Sources []struct {
				Date    string `json:"date"`
				Content string `json:"content"`
			} `json:"sources"`
		} `json:"insight"`
	}
	if err := json.Unmarshal(raw, &set); err != nil {
		t.Fatal(err)
	}
	provider := ai.NewOpenAILLM(baseURL, apiKey, model, 120*time.Second, 3)

	versions := []struct{ name, prompt string }{
		{"v2", prompts.InsightV2},
		{"v3", prompts.InsightV3},
		{"v4", prompts.InsightV4},
	}
	var answers []*evalAnswer
	var wait sync.WaitGroup
	slots := make(chan struct{}, 4)
	for _, version := range versions {
		tmpl := template.Must(template.New("insight").Parse(version.prompt))
		for _, item := range set.Insight {
			var sources []SourceRecord
			for i, entry := range item.Sources {
				date, err := time.Parse("2006-01-02", entry.Date)
				if err != nil {
					t.Fatal(err)
				}
				sources = append(sources, SourceRecord{
					Type: "journal", ID: fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1),
					Date: date, Content: entry.Content,
				})
			}
			contextText, included := buildInsightContext(sources)
			var prompt strings.Builder
			if err := tmpl.Execute(&prompt, promptData{
				Language: "id", PeriodStart: "2026-11-01", PeriodEnd: "2026-11-30",
				Focus: "none", Context: contextText, Today: "2026-12-09",
			}); err != nil {
				t.Fatal(err)
			}
			for run := 1; run <= item.Runs; run++ {
				answer := &evalAnswer{Version: version.name, Key: item.Key, Run: run}
				answers = append(answers, answer)
				request := ai.GenerateRequest{
					Model: model, System: prompt.String(),
					Messages:       []ai.Message{{Role: ai.RoleUser, Content: "Generate the insight from the provided sources."}},
					Temperature:    insightTemperature,
					MaxTokens:      insightMaxTokens,
					ResponseSchema: insightSchema,
					SessionID:      "eval-insight:" + version.name + item.Key,
				}
				wait.Add(1)
				slots <- struct{}{}
				go func() {
					defer wait.Done()
					defer func() { <-slots }()
					response, err := provider.Generate(context.Background(), request)
					if err != nil {
						answer.Error = err.Error()
						return
					}
					answer.Answer, answer.Finish = response.Content, response.FinishReason
					answer.Input, answer.Output = response.Usage.InputTokens, response.Usage.OutputTokens
					output, err := parseInsightResponse(response.Content)
					if err == nil {
						var reason string
						_, reason, err = validateInsightOutput(output, sources, included)
						answer.Rejected = reason
					}
					if err != nil {
						answer.Rejected = err.Error()
					}
				}()
			}
		}
	}
	wait.Wait()

	out, err := json.MarshalIndent(map[string]any{"model": model, "answers": answers}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(report, out, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d answers written", len(answers))
}

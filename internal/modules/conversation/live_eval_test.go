//go:build liveeval

// Compares Companion v2 and v3 on a real model with synthetic cases:
//
//	AI_BASE_URL=... AI_API_KEY=... AI_MODEL=... EVAL_COMPANION_REPORT=out.json \
//	  go test -tags liveeval -run TestLiveCompanionPrompt -timeout 30m ./internal/modules/conversation
//
// Prompt, safety handling and request settings are the production ones.
package conversation

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"testing"
	"text/template"
	"time"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/journal"
	"github.com/ridwanafazn/sela-server/internal/modules/memory"
	"github.com/ridwanafazn/sela-server/internal/platform/safety"
	"github.com/ridwanafazn/sela-server/prompts"
)

type evalCase struct {
	Key      string `json:"key"`
	Runs     int    `json:"runs"`
	Message  string `json:"message"`
	Journals []struct {
		Date    string `json:"date"`
		Content string `json:"content"`
	} `json:"journals"`
	Memories []struct {
		Category string `json:"category"`
		Content  string `json:"content"`
	} `json:"memories"`
}

type evalAnswer struct {
	Version string `json:"version"`
	Key     string `json:"key"`
	Run     int    `json:"run"`
	Level   string `json:"safety_level"`
	Answer  string `json:"answer"`
	Finish  string `json:"finish_reason"`
	Input   int    `json:"input_tokens"`
	Output  int    `json:"output_tokens"`
	Error   string `json:"error,omitempty"`
}

func TestLiveCompanionPrompt(t *testing.T) {
	baseURL, apiKey, model := os.Getenv("AI_BASE_URL"), os.Getenv("AI_API_KEY"), os.Getenv("AI_MODEL")
	report := os.Getenv("EVAL_COMPANION_REPORT")
	if baseURL == "" || apiKey == "" || model == "" || report == "" {
		t.Skip("set AI_BASE_URL, AI_API_KEY, AI_MODEL and EVAL_COMPANION_REPORT")
	}
	raw, err := os.ReadFile("../../../test/eval/past_writing.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var set struct {
		Companion []evalCase `json:"companion"`
	}
	if err := json.Unmarshal(raw, &set); err != nil {
		t.Fatal(err)
	}
	resources, err := safety.NewService("")
	if err != nil {
		t.Fatal(err)
	}
	provider := ai.NewOpenAILLM(baseURL, apiKey, model, 120*time.Second, 3)
	const language, style, timezone = "id", "adaptive", "Asia/Jakarta"

	active := companionTemplate
	defer func() { companionTemplate = active }()
	versions := []struct{ name, prompt string }{
		{"v2", prompts.CompanionV2},
		{"v3", prompts.CompanionV3},
	}

	var answers []*evalAnswer
	var wait sync.WaitGroup
	slots := make(chan struct{}, 4)
	for _, version := range versions {
		companionTemplate = template.Must(template.New("companion").Parse(version.prompt))
		for _, item := range set.Companion {
			var journals []journal.RetrievedJournal
			for i, entry := range item.Journals {
				date, err := time.Parse("2006-01-02", entry.Date)
				if err != nil {
					t.Fatal(err)
				}
				journals = append(journals, journal.RetrievedJournal{
					JournalID: fmt.Sprintf("j%d", i+1), Content: entry.Content, EntryDate: date,
				})
			}
			var memories []memory.RetrievedMemory
			for i, entry := range item.Memories {
				category := entry.Category
				memories = append(memories, memory.RetrievedMemory{
					ID: fmt.Sprintf("m%d", i+1), Content: entry.Content, Category: &category,
					Status: "active", Confidence: 0.9,
				})
			}
			assessment := safety.Assess(item.Message)
			if assessment.Level == safety.LevelCrisis {
				// Production answers with the fixed escalation text; no model call.
				answers = append(answers, &evalAnswer{Version: version.name, Key: item.Key, Level: string(assessment.Level)})
				continue
			}
			note := ""
			if assessment.Level == safety.LevelElevated {
				note = resources.ElevatedInstruction(language, timezone, assessment.Category)
			}
			system, err := BuildSystemPrompt(language, style, journals, memories, note)
			if err != nil {
				t.Fatal(err)
			}
			for run := 1; run <= item.Runs; run++ {
				answer := &evalAnswer{Version: version.name, Key: item.Key, Run: run, Level: string(assessment.Level)}
				answers = append(answers, answer)
				request := ai.GenerateRequest{
					Model: model, System: system,
					Messages:    []ai.Message{{Role: ai.RoleUser, Content: item.Message}},
					Temperature: 0.7, MaxTokens: maxOutputTokens,
					SessionID: "eval-companion:" + version.name + item.Key,
				}
				elevated := assessment.Level == safety.LevelElevated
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
					answer.Answer = response.Content
					if elevated {
						answer.Answer = resources.EnsureElevatedFooter(answer.Answer, language, timezone)
					}
					answer.Finish = response.FinishReason
					answer.Input, answer.Output = response.Usage.InputTokens, response.Usage.OutputTokens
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

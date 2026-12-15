//go:build liveeval

// Compares Companion v4 and v5, each with its history budget, on a real model
// with the synthetic cases in test/eval/companion_v5.v1.json:
//
//	AI_BASE_URL=... AI_API_KEY=... AI_MODEL=... EVAL_V5_REPORT=out.json \
//	  go test -tags liveeval -run TestLiveCompanionV5 -timeout 30m ./internal/modules/conversation
//
// Prompt, safety handling, history trimming and cut handling are the production
// ones. The patterns catch what can be counted; read the report for the rest.
package conversation

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"text/template"
	"time"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/journal"
	"github.com/ridwanafazn/sela-server/internal/platform/safety"
	"github.com/ridwanafazn/sela-server/prompts"
)

type v5Case struct {
	Key      string `json:"key"`
	Message  string `json:"message"`
	Journals []struct {
		Date    string `json:"date"`
		Content string `json:"content"`
	} `json:"journals"`
	History []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"history"`
	All          []string `json:"all"`
	None         []string `json:"none"`
	MaxWords     int      `json:"max_words"`
	MaxQuestions int      `json:"max_questions"`
	Crisis       bool     `json:"crisis"`
}

type v5Answer struct {
	Version  string   `json:"version"`
	Key      string   `json:"key"`
	Run      int      `json:"run"`
	Answer   string   `json:"answer"`
	Problems []string `json:"problems"`
	Words    int      `json:"words"`
	HitLimit bool     `json:"hit_limit"`
	Input    int      `json:"input_tokens"`
	Output   int      `json:"output_tokens"`
}

var quoted = regexp.MustCompile(`"[^"\n]*"`)

func (c v5Case) problems(answer string) []string {
	var found []string
	for _, pattern := range c.All {
		if !regexp.MustCompile("(?i)" + pattern).MatchString(answer) {
			found = append(found, "missing "+pattern)
		}
	}
	for _, pattern := range c.None {
		if regexp.MustCompile("(?i)" + pattern).MatchString(answer) {
			found = append(found, "has "+pattern)
		}
	}
	if words := len(strings.Fields(answer)); c.MaxWords > 0 && words > c.MaxWords {
		found = append(found, fmt.Sprintf("%d words, limit %d", words, c.MaxWords))
	}
	// A question inside a sample sentence is not a question to the user.
	if asked := strings.Count(quoted.ReplaceAllString(answer, ""), "?"); c.MaxQuestions > 0 && asked > c.MaxQuestions {
		found = append(found, fmt.Sprintf("%d questions, limit %d", asked, c.MaxQuestions))
	}
	return found
}

func TestLiveCompanionV5(t *testing.T) {
	baseURL, apiKey, model := os.Getenv("AI_BASE_URL"), os.Getenv("AI_API_KEY"), os.Getenv("AI_MODEL")
	report := os.Getenv("EVAL_V5_REPORT")
	if baseURL == "" || apiKey == "" || model == "" || report == "" {
		t.Skip("set AI_BASE_URL, AI_API_KEY, AI_MODEL and EVAL_V5_REPORT")
	}
	runs := 3
	if value, err := strconv.Atoi(os.Getenv("EVAL_V5_RUNS")); err == nil && value > 0 {
		runs = value
	}
	raw, err := os.ReadFile("../../../test/eval/companion_v5.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var set struct {
		Companion []v5Case `json:"companion"`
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
	versions := []struct {
		name, prompt string
		budget       int
		help         string
	}{
		{"v4", prompts.CompanionV4, 1500, ""},
		{"v5", prompts.CompanionV5, historyTokenBudget, resources.HelpContacts(language, timezone)},
	}

	var answers []*v5Answer
	var wait sync.WaitGroup
	slots := make(chan struct{}, 6)
	for _, version := range versions {
		companionTemplate = template.Must(template.New("companion").Parse(version.prompt))
		for _, item := range set.Companion {
			if only := os.Getenv("EVAL_V5_ONLY"); only != "" && !strings.Contains(only, item.Key) {
				continue
			}
			assessment := safety.Assess(item.Message)
			if item.Crisis {
				// Production answers with the fixed text and never calls the model.
				if assessment.Level != safety.LevelCrisis {
					t.Errorf("%s: not treated as a crisis (%s)", item.Key, assessment.Level)
				}
				continue
			}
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
			note := ""
			if assessment.Level == safety.LevelElevated {
				note = resources.ElevatedInstruction(language, timezone, assessment.Category)
			}
			system, err := BuildSystemPromptWithTrackers(language, style, journals, nil, "", "", note, version.help)
			if err != nil {
				t.Fatal(err)
			}
			var recent []Message
			for _, turn := range item.History {
				recent = append(recent, Message{Role: turn.Role, Content: turn.Content})
			}
			recent = append(recent, Message{Role: RoleUser, Content: item.Message})
			request := ai.GenerateRequest{
				Model: model, System: system, Messages: BuildMessages(recent, version.budget),
				Temperature: 0.7, MaxTokens: maxOutputTokens,
			}
			for run := 1; run <= runs; run++ {
				answer := &v5Answer{Version: version.name, Key: item.Key, Run: run}
				answers = append(answers, answer)
				call := request
				call.SessionID = fmt.Sprintf("eval-%s-%s-%d", answer.Version, answer.Key, answer.Run)
				wait.Add(1)
				slots <- struct{}{}
				go func() {
					defer wait.Done()
					defer func() { <-slots }()
					reply, err := completeReply(context.Background(), provider, call, language, continueWithin)
					if err != nil {
						answer.Problems = []string{"model call failed: " + err.Error()}
						return
					}
					answer.Answer = reply.Content
					if assessment.Level == safety.LevelElevated {
						answer.Answer = resources.EnsureElevatedFooter(answer.Answer, language, timezone)
					}
					answer.Words = len(strings.Fields(answer.Answer))
					answer.HitLimit = reply.HitLimit
					answer.Input, answer.Output = reply.Usage.InputTokens, reply.Usage.OutputTokens
					answer.Problems = item.problems(answer.Answer)
					if reply.HitLimit {
						answer.Problems = append(answer.Problems, "hit the output limit")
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
	for _, version := range versions {
		passed, total, input, output, words := 0, 0, 0, 0, 0
		failures := map[string]int{}
		for _, answer := range answers {
			if answer.Version != version.name {
				continue
			}
			total++
			input, output, words = input+answer.Input, output+answer.Output, words+answer.Words
			if len(answer.Problems) == 0 {
				passed++
				continue
			}
			for _, problem := range answer.Problems {
				failures[answer.Key+": "+problem]++
			}
		}
		t.Logf("%s: %d/%d pass; per reply %d input, %d output tokens, %d words", version.name, passed, total,
			input/max(total, 1), output/max(total, 1), words/max(total, 1))
		for failure, count := range failures {
			t.Logf("%s   %dx %s", version.name, count, failure)
		}
	}
}

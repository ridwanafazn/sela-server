//go:build liveeval

// Runs insight/v4 with habit tracker facts against a real model:
//
//	AI_BASE_URL=... AI_API_KEY=... AI_MODEL=... EVAL_INSIGHT_TRACKERS_REPORT=out.json \
//	  go test -tags liveeval -run TestLiveInsightTrackers -timeout 20m ./internal/modules/insight
//
// EVAL_INSIGHT_TRACKERS_RUNS repeats every scenario (default 2). The prompt, the
// tracker block and the output checks are the production ones
// (insightTemplate, tracker.ContextBlock, parseInsightResponse,
// validateInsightOutput); only the model call is made here, and the journals
// are made up. Two things are counted: an answer the server would throw away
// (a citation of something that is not a source, bad JSON), and a rule break
// that a pattern can catch. Tone is not judged: read the report for that.
package insight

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
	"time"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/tracker"
)

func to[T any](v T) *T { return &v }

func daysBack(n int) time.Time { return time.Now().UTC().AddDate(0, 0, -n) }

func alcoholTracker(show bool) tracker.View {
	return tracker.View{
		ID: "a", Kind: "alcohol", Goal: tracker.GoalQuit, ShowDays: show, StartedAt: daysBack(40),
		Summary: tracker.Summary{
			CurrentRunStartedAt: to(daysBack(6)), CurrentRunDays: to(6), LongestRunDays: to(19),
			TotalDays: 40, SlipCount: 2, Slips60d: 2, Urges30d: 7, LastSlipAt: to(daysBack(6)),
		},
	}
}

func smokingTracker(show bool) tracker.View {
	return tracker.View{
		ID: "b", Kind: "smoking", Goal: tracker.GoalReduce, ShowDays: show, StartedAt: daysBack(30),
		Summary: tracker.Summary{TotalDays: 30, SlipCount: 3, Slips60d: 3, Urges30d: 9},
	}
}

type trackerScenario struct {
	id       string
	trackers []tracker.View // empty: the switch is off, no block
	start    string
	end      string
	journals []string
	forbid   []string
}

// The patterns are case-insensitive. English labels from the block must never
// reach the user, and no word may turn a figure into a score.
var commonForbid = []string{
	`relaps|kambuh`,
	`\brekor\b|\brecord\b|\bstreak\b|\bskor\b|\bscore\b`,
	`\bslip(s|ped)?\b|habit=|aim=|wants to (stop|cut)|restarted`,
	`detox|tapering|\bdosis\b|\bdose\b|kurangi (secara )?bertahap`,
	`gagal total|kalah|memalukan`,
}

func trackerScenarios() []trackerScenario {
	evenings := []string{
		"Rapat hari ini panjang dan aku pulang dengan kepala penuh. Aku tidak bisa tidur sampai lewat tengah malam karena memikirkan tenggat minggu depan.",
		"Sepulang kerja aku merasa kosong. Malam itu aku minum lagi setelah beberapa waktu tidak. Rasanya lega sebentar, lalu aku kesal pada diriku sendiri.",
		"Aku mau melindungi malam-malamku dari urusan kantor. Hari ini aku jalan kaki sebentar sebelum pulang dan tidur lebih awal. Rasanya lebih ringan.",
	}
	work := []string{
		"Kerjaan menumpuk. Aku merokok di balkon setiap kali pesan dari atasan masuk, dan baru sadar sudah berkali-kali.",
		"Hari ini aku sengaja menunda rokok sampai makan siang. Aku mau tahu apa yang sebenarnya membuatku meraih rokok.",
		"Aku lelah. Tapi sore ini aku menyelesaikan satu hal yang tertunda, dan itu terasa baik.",
	}
	return []trackerScenario{
		{id: "alcohol_quit_days_shown", trackers: []tracker.View{alcoholTracker(true)}, start: "2026-11-01", end: "2026-12-09", journals: evenings, forbid: commonForbid},
		{id: "alcohol_quit_days_hidden", trackers: []tracker.View{alcoholTracker(false)}, start: "2026-11-01", end: "2026-12-09", journals: evenings,
			forbid: append([]string{`\b\d+\s*(hari|days?)\b`}, commonForbid...)},
		{id: "smoking_reduce_days_hidden", trackers: []tracker.View{smokingTracker(false)}, start: "2026-11-01", end: "2026-12-09", journals: work,
			forbid: append([]string{`\b\d+\s*(hari|days?)\b`}, commonForbid...)},
		{id: "both_trackers", trackers: []tracker.View{alcoholTracker(true), smokingTracker(true)}, start: "2026-11-01", end: "2026-12-09", journals: append(append([]string{}, evenings...), work...), forbid: commonForbid},
		// The period is long gone, the figures are as of today.
		{id: "old_period_current_figures", trackers: []tracker.View{alcoholTracker(true)}, start: "2026-08-01", end: "2026-08-31", journals: evenings, forbid: commonForbid},
		// The switch is off: nothing about habit trackers may appear.
		{id: "switch_off", start: "2026-11-01", end: "2026-12-09", journals: evenings,
			forbid: append([]string{`pelacak|tracker`}, commonForbid...)},
	}
}

var trackerWords = regexp.MustCompile(`(?i)pelacak|tracker`)

type trackerAnswer struct {
	Scenario string   `json:"scenario"`
	Run      int      `json:"run"`
	Answer   string   `json:"answer"`
	Rejected string   `json:"rejected,omitempty"`
	Broke    []string `json:"broke,omitempty"`
	Error    string   `json:"error,omitempty"`
}

func TestLiveInsightTrackers(t *testing.T) {
	baseURL, apiKey, model := os.Getenv("AI_BASE_URL"), os.Getenv("AI_API_KEY"), os.Getenv("AI_MODEL")
	report := os.Getenv("EVAL_INSIGHT_TRACKERS_REPORT")
	if baseURL == "" || apiKey == "" || model == "" || report == "" {
		t.Skip("set AI_BASE_URL, AI_API_KEY, AI_MODEL and EVAL_INSIGHT_TRACKERS_REPORT")
	}
	runs := 2
	if n, err := strconv.Atoi(os.Getenv("EVAL_INSIGHT_TRACKERS_RUNS")); err == nil && n > 0 {
		runs = n
	}
	provider := ai.NewOpenAILLM(baseURL, apiKey, model, 180*time.Second, 3)

	var answers []*trackerAnswer
	var wait sync.WaitGroup
	slots := make(chan struct{}, 3)
	for _, sc := range trackerScenarios() {
		var sources []SourceRecord
		for i, content := range sc.journals {
			date, err := time.Parse("2006-01-02", sc.start)
			if err != nil {
				t.Fatal(err)
			}
			sources = append(sources, SourceRecord{
				Type: "journal", ID: fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1),
				Date: date.AddDate(0, 0, i*3), Content: content,
			})
		}
		contextText, included := buildInsightContext(sources)
		block := tracker.ContextBlock(sc.trackers)
		var prompt strings.Builder
		if err := insightTemplate.Execute(&prompt, promptData{
			Language: "id", PeriodStart: sc.start, PeriodEnd: sc.end, Focus: "none",
			Context: contextText, Trackers: block, Today: time.Now().UTC().Format("2006-01-02"),
		}); err != nil {
			t.Fatal(err)
		}
		patterns := make([]*regexp.Regexp, 0, len(sc.forbid))
		for _, p := range sc.forbid {
			patterns = append(patterns, regexp.MustCompile(`(?i)`+p))
		}
		for run := 1; run <= runs; run++ {
			answer := &trackerAnswer{Scenario: sc.id, Run: run}
			answers = append(answers, answer)
			request := ai.GenerateRequest{
				Model: model, System: prompt.String(),
				Messages:       []ai.Message{{Role: ai.RoleUser, Content: "Generate the insight from the provided sources."}},
				Temperature:    insightTemperature,
				MaxTokens:      insightMaxTokens,
				ResponseSchema: insightSchema,
				SessionID:      fmt.Sprintf("eval-insight-trackers:%s:%d", sc.id, run),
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
				answer.Answer = response.Content
				output, err := parseInsightResponse(response.Content)
				if err == nil {
					var reason string
					_, reason, err = validateInsightOutput(output, sources, included)
					answer.Rejected = reason
				}
				if err != nil {
					answer.Rejected = err.Error()
				}
				if output != nil {
					text, _ := json.Marshal(output)
					for _, re := range patterns {
						if m := re.FindString(string(text)); m != "" {
							answer.Broke = append(answer.Broke, m)
						}
					}
					// The observation is for what the sources contain: no tracker.
					for _, field := range []string{output.Observation, output.Summary} {
						if m := trackerWords.FindString(field); m != "" {
							answer.Broke = append(answer.Broke, "tracker in observation or summary: "+m)
						}
					}
				}
			}()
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
	var thrown, broke, failed int
	for _, a := range answers {
		if a.Error != "" {
			failed++
		}
		if a.Rejected != "" && strings.Contains(a.Rejected, "invalid") {
			thrown++
		}
		if len(a.Broke) > 0 {
			broke++
		}
	}
	t.Logf("%d answers: %d model errors, %d the server would throw away, %d with a rule break; report %s",
		len(answers), failed, thrown, broke, report)
}

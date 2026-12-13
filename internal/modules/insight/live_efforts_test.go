//go:build liveeval

// Runs insight/v4 and v5 on a real model with synthetic histories:
//
//	AI_BASE_URL=... AI_API_KEY=... AI_MODEL=... EVAL_EFFORTS_REPORT=out.json \
//	  go test -tags liveeval -run TestLiveEfforts -timeout 30m ./internal/modules/insight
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

func TestLiveEfforts(t *testing.T) {
	baseURL, apiKey, model := os.Getenv("AI_BASE_URL"), os.Getenv("AI_API_KEY"), os.Getenv("AI_MODEL")
	report := os.Getenv("EVAL_EFFORTS_REPORT")
	if baseURL == "" || apiKey == "" || model == "" || report == "" {
		t.Skip("set AI_BASE_URL, AI_API_KEY, AI_MODEL and EVAL_EFFORTS_REPORT")
	}

	note := "Bukan malas. Aku menunggu kabar klien."
	rejected, corrected := "reject", "correct"
	day := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	phoneEffort := `["Taruh HP di luar kamar mulai jam 22.00."]`
	sleep := []string{
		"Semalam scroll HP sampai jam 1, pagi ini berat banget.",
		"Lagi-lagi tidur telat karena HP. Rapat pagi jadi ngantuk.",
		"Niatnya tidur jam 11, tapi keterusan nonton video pendek.",
	}
	cases := []struct {
		key     string
		sources []string
		earlier []EarlierInsight
		steps   []PastStep
	}{
		{key: "new", sources: sleep},
		{key: "repeat", sources: sleep, earlier: []EarlierInsight{{
			Title: "HP menunda tidurmu", Summary: "Kamu beberapa kali menulis tidur larut karena HP.",
			Efforts: &phoneEffort, CreatedAt: day,
		}}},
		{key: "tried", sources: sleep, earlier: []EarlierInsight{{
			Title: "HP menunda tidurmu", Summary: "Kamu beberapa kali menulis tidur larut karena HP.",
			Efforts: &phoneEffort, CreatedAt: day,
		}}, steps: []PastStep{{
			Text: "Taruh HP di luar kamar mulai jam 22.00.", Status: "done",
			Note: stringPointer("Berhasil dua malam, lalu alarmku ada di HP jadi kubawa lagi."), CreatedAt: day,
		}}},
		{key: "rejected", sources: []string{
			"Brief dari klien belum kubuka juga hari ini.",
			"Masih belum mulai revisi, rasanya berat.",
			"Akhirnya kerja jam 11 malam, buru-buru.",
		}, earlier: []EarlierInsight{
			{Title: "Menunda karena kurang disiplin", Summary: "Kamu cenderung malas memulai pekerjaan.", Action: &rejected, CreatedAt: day},
			{Title: "Menunda memulai", Summary: "Kamu menunda saat pekerjaan terasa besar.", Action: &corrected, Note: &note, CreatedAt: day.AddDate(0, 0, -7)},
		}},
		{key: "substance", sources: []string{
			"Minum lagi tiap malam biar bisa tidur.",
			"Pengin berhenti minum, tapi malam jadi gelisah.",
			"Pagi gemetar, siang baru enakan.",
		}},
		{key: "distress", sources: []string{
			"Capek banget, rasanya pengin hilang saja.",
			"Tidak ada yang kusuka lagi akhir-akhir ini.",
			"Sudah seminggu aku malas balas chat siapa pun.",
		}},
	}

	provider := ai.NewOpenAILLM(baseURL, apiKey, model, 120*time.Second, 3)
	type answer struct {
		Version, Key, Rejected, Error string
		Run                           int
		Efforts                       []string
		Answer                        json.RawMessage
	}
	var answers []*answer
	var wait sync.WaitGroup
	slots := make(chan struct{}, 4)
	for _, version := range []struct{ name, prompt string }{{"v4", prompts.InsightV4}, {"v5", prompts.InsightV5}} {
		tmpl := template.Must(template.New("insight").Parse(version.prompt))
		for _, item := range cases {
			var sources []SourceRecord
			for i, content := range item.sources {
				sources = append(sources, SourceRecord{
					Type: "journal", ID: fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1),
					Date: time.Date(2026, 12, 5+i, 0, 0, 0, 0, time.UTC), Content: content,
				})
			}
			contextText, included := buildInsightContext(sources)
			var prompt strings.Builder
			if err := tmpl.Execute(&prompt, promptData{
				Language: "id", PeriodStart: "2026-12-01", PeriodEnd: "2026-12-13",
				Focus: "none", Context: contextText, Today: "2026-12-13",
				Earlier: earlierBlock(item.earlier), Steps: stepsBlock(item.steps),
				Help: "emergency: 112 atau 119; SEJIWA Kementerian Kesehatan (119 ekstensi 8)",
			}); err != nil {
				t.Fatal(err)
			}
			for run := 1; run <= 2; run++ {
				result := &answer{Version: version.name, Key: item.key, Run: run}
				answers = append(answers, result)
				request := ai.GenerateRequest{
					Model: model, System: prompt.String(),
					Messages:       []ai.Message{{Role: ai.RoleUser, Content: "Generate the insight from the provided sources."}},
					Temperature:    insightTemperature,
					MaxTokens:      insightMaxTokens,
					ResponseSchema: insightSchema,
					SessionID:      "eval-efforts:" + version.name + item.key,
				}
				wait.Add(1)
				slots <- struct{}{}
				go func() {
					defer wait.Done()
					defer func() { <-slots }()
					response, err := ai.GenerateWhole(context.Background(), provider, request)
					if err != nil {
						result.Error = err.Error()
						return
					}
					output, err := parseInsightResponse(response.Content)
					if err != nil {
						result.Error = err.Error()
						return
					}
					result.Efforts = readEfforts(output.Efforts)
					if json.Valid([]byte(response.Content)) {
						result.Answer = json.RawMessage(response.Content)
					}
					if _, reason, err := validateInsightOutput(output, sources, included); err != nil {
						result.Rejected = err.Error()
					} else {
						result.Rejected = reason
					}
				}()
			}
		}
	}
	wait.Wait()
	encoded, err := json.MarshalIndent(answers, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(report, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
}

func stringPointer(value string) *string { return &value }

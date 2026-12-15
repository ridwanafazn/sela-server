//go:build liveeval

// Prints companion/v6 answers to a first story, with no journals or memories:
//
//	AI_BASE_URL=... AI_API_KEY=... AI_MODEL=... EVAL_FIRST_DAY_REPORT=out.txt \
//	  go test -tags liveeval -run TestLiveFirstDay -timeout 10m ./internal/modules/conversation
package conversation

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
)

func TestLiveFirstDay(t *testing.T) {
	baseURL, apiKey, model := os.Getenv("AI_BASE_URL"), os.Getenv("AI_API_KEY"), os.Getenv("AI_MODEL")
	report := os.Getenv("EVAL_FIRST_DAY_REPORT")
	if baseURL == "" || apiKey == "" || model == "" || report == "" {
		t.Skip("set AI_BASE_URL, AI_API_KEY, AI_MODEL and EVAL_FIRST_DAY_REPORT")
	}
	system, err := BuildSystemPromptWithTrackers("id", "gentle", nil, nil, "", "", "",
		"emergency: 112 atau 119")
	if err != nil {
		t.Fatal(err)
	}
	provider := ai.NewOpenAILLM(baseURL, apiKey, model, 120*time.Second, 3)
	var out strings.Builder
	for _, story := range []string{
		"Aku baru pindah kerja dan tiap rapat aku diam saja, takut salah ngomong.",
		"Berantem lagi sama pasangan soal uang. Capek, aku cuma mau cerita.",
		"Akhir-akhir ini susah tidur, kepikiran terus soal skripsi. Harus gimana?",
		"halo",
	} {
		response, err := ai.GenerateWhole(context.Background(), provider, ai.GenerateRequest{
			Model: model, System: system,
			Messages:    []ai.Message{{Role: ai.RoleUser, Content: story}},
			Temperature: 0.7, MaxTokens: maxOutputTokens,
		})
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&out, "## %s\n\n%s\n\n", story, response.Content)
	}
	if err := os.WriteFile(report, []byte(out.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

package conversation

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
)

type sequenceLLM struct {
	replies  []ai.GenerateResponse
	failFrom int
	// emptyUntil makes the first calls spend the whole limit on nothing.
	emptyUntil int
	requests   []ai.GenerateRequest
}

func (s *sequenceLLM) Generate(_ context.Context, request ai.GenerateRequest) (*ai.GenerateResponse, error) {
	s.requests = append(s.requests, request)
	if s.failFrom > 0 && len(s.requests) >= s.failFrom {
		return nil, ai.ErrUnavailable
	}
	if len(s.requests) <= s.emptyUntil {
		return nil, ai.ErrOutputLimit
	}
	reply := s.replies[len(s.requests)-1-s.emptyUntil]
	return &reply, nil
}

func cut(content string) ai.GenerateResponse {
	return ai.GenerateResponse{Content: content, FinishReason: "length", Usage: ai.Usage{InputTokens: 10, OutputTokens: 100}}
}

func done(content string) ai.GenerateResponse {
	return ai.GenerateResponse{Content: content, FinishReason: "stop", Usage: ai.Usage{InputTokens: 12, OutputTokens: 30}}
}

var question = ai.GenerateRequest{Messages: []ai.Message{{Role: ai.RoleUser, Content: "kenapa?"}}}

const broken = "**1. Bicara.** Mulai kecil.\n\n**3. Tub"

func TestCompleteReplyLeavesAFinishedReplyAlone(t *testing.T) {
	llm := &sequenceLLM{replies: []ai.GenerateResponse{done("Sudah selesai.")}}

	reply, err := completeReply(context.Background(), llm, question, "id", time.Minute)
	if err != nil || reply.Content != "Sudah selesai." || reply.HitLimit || reply.Cut || len(llm.requests) != 1 {
		t.Fatalf("reply = %+v, calls = %d, err = %v", reply, len(llm.requests), err)
	}
}

func TestCompleteReplyRetriesWhenNothingCameOut(t *testing.T) {
	llm := &sequenceLLM{emptyUntil: 1, replies: []ai.GenerateResponse{done("Jawaban.")}}
	request := question
	request.MaxTokens = 100

	reply, err := completeReply(context.Background(), llm, request, "id", time.Minute)
	if err != nil || reply.Content != "Jawaban." {
		t.Fatalf("reply = %+v, err = %v", reply, err)
	}
	if len(llm.requests) != 2 || llm.requests[1].MaxTokens != 200 {
		t.Fatalf("requests = %+v", llm.requests)
	}

	stuck := &sequenceLLM{emptyUntil: 2}
	if _, err := completeReply(context.Background(), stuck, request, "id", time.Minute); !errors.Is(err, ai.ErrOutputLimit) {
		t.Fatalf("err = %v, want output limit", err)
	}
}

func TestCompleteReplyContinuesACutReply(t *testing.T) {
	llm := &sequenceLLM{replies: []ai.GenerateResponse{cut(broken), done("**3. Tubuh.** Latih hamstring.")}}

	reply, err := completeReply(context.Background(), llm, question, "id", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	want := "**1. Bicara.** Mulai kecil.\n\n**3. Tubuh.** Latih hamstring."
	if reply.Content != want || !reply.HitLimit || reply.Cut {
		t.Fatalf("reply = %+v", reply)
	}
	if reply.Usage.OutputTokens != 130 || reply.Usage.InputTokens != 22 {
		t.Fatalf("usage of both calls not counted: %+v", reply.Usage)
	}
	sent := llm.requests[1].Messages
	if len(sent) != 3 || sent[1].Role != ai.RoleAssistant || strings.Contains(sent[1].Content, "Tub") {
		t.Fatalf("continuation messages = %+v", sent)
	}
	if len(llm.requests[0].Messages) != 1 {
		t.Fatal("the first request was changed")
	}
}

func TestCompleteReplyNeverHidesACut(t *testing.T) {
	cases := map[string]struct {
		llm    *sequenceLLM
		within time.Duration
		calls  int
	}{
		"continuation cut too":  {&sequenceLLM{replies: []ai.GenerateResponse{cut(broken), cut("**3. Tubuh.** Latih.\n\nLalu peregang")}}, time.Minute, 2},
		"continuation fails":    {&sequenceLLM{replies: []ai.GenerateResponse{cut(broken)}, failFrom: 2}, time.Minute, 2},
		"no time left to retry": {&sequenceLLM{replies: []ai.GenerateResponse{cut(broken)}}, 0, 1},
	}
	for name, test := range cases {
		reply, err := completeReply(context.Background(), test.llm, question, "id", test.within)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !reply.Cut || !strings.HasSuffix(reply.Content, cutNotice("id")) || len(test.llm.requests) != test.calls {
			t.Fatalf("%s: reply = %+v, calls = %d", name, reply, len(test.llm.requests))
		}
		if strings.Contains(reply.Content, "Tub\n") || strings.Contains(reply.Content, "peregang") {
			t.Fatalf("%s: broken tail kept: %q", name, reply.Content)
		}
	}
}

func TestCompleteReplyPassesOnAFirstFailure(t *testing.T) {
	llm := &sequenceLLM{failFrom: 1}
	if _, err := completeReply(context.Background(), llm, question, "id", time.Minute); !errors.Is(err, ai.ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
}

func TestBuildMessagesKeepsTheEndOfALongReply(t *testing.T) {
	long := strings.Repeat("Isi panjang sekali. ", historyTokenBudget/2) + "AKHIR BALASAN"
	messages := BuildMessages([]Message{
		{Role: RoleUser, Content: "kenapa?"},
		{Role: RoleAssistant, Content: long},
		{Role: RoleUser, Content: "lanjutkan"},
	}, historyTokenBudget)

	if len(messages) != 2 || messages[0].Role != ai.RoleAssistant || messages[1].Content != "lanjutkan" {
		t.Fatalf("got %d messages", len(messages))
	}
	if !strings.HasSuffix(messages[0].Content, "AKHIR BALASAN") || len(messages[0].Content) >= len(long) {
		t.Fatalf("reply not trimmed from the start: %d of %d", len(messages[0].Content), len(long))
	}
}

func TestTrimBrokenTail(t *testing.T) {
	for input, want := range map[string]string{
		"Satu.\nDua belum":            "Satu.",
		"Satu. Dua belum":             "Satu.",
		"Intro.\n\n**3. Tub":          "Intro.",
		"Selesai di sini.":            "Selesai di sini.",
		"Langkah:\n- jalan\n- tid":    "Langkah:\n- jalan",
		"kalimat tanpa akhir sama se": "kalimat tanpa akhir sama se",
	} {
		if got, _ := trimBrokenTail(input); got != want {
			t.Errorf("trimBrokenTail(%q) = %q, want %q", input, got, want)
		}
	}
}

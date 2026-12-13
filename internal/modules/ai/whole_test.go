package ai

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type scripted struct {
	steps []step
	asked []int
}

type step struct {
	finish string
	err    error
}

func (s *scripted) Generate(_ context.Context, request GenerateRequest) (*GenerateResponse, error) {
	next := s.steps[len(s.asked)]
	s.asked = append(s.asked, request.MaxTokens)
	if next.err != nil {
		return nil, next.err
	}
	return &GenerateResponse{FinishReason: next.finish, Usage: Usage{InputTokens: 10, OutputTokens: 5}}, nil
}

func TestGenerateWhole(t *testing.T) {
	cut := step{finish: FinishReasonLength}
	done := step{finish: "stop"}
	empty := step{err: ErrOutputLimit}

	for name, test := range map[string]struct {
		steps []step
		asked int
		input int
		err   error
	}{
		"whole the first time": {steps: []step{done}, asked: 1, input: 10},
		"cut then whole":       {steps: []step{cut, done}, asked: 2, input: 20},
		"nothing then whole":   {steps: []step{empty, done}, asked: 2, input: 10},
		"cut twice":            {steps: []step{cut, cut}, asked: 2, err: ErrOutputLimit},
		"another failure":      {steps: []step{{err: ErrTimeout}}, asked: 1, err: ErrTimeout},
	} {
		t.Run(name, func(t *testing.T) {
			llm := &scripted{steps: test.steps}
			response, err := GenerateWhole(context.Background(), llm, GenerateRequest{MaxTokens: 100})
			if !errors.Is(err, test.err) {
				t.Fatalf("err = %v, want %v", err, test.err)
			}
			if len(llm.asked) != test.asked || (test.asked == 2 && llm.asked[1] != 200) {
				t.Fatalf("asked with %v", llm.asked)
			}
			if err == nil && response.Usage.InputTokens != test.input {
				t.Fatalf("input tokens = %d, want %d", response.Usage.InputTokens, test.input)
			}
		})
	}
}

func TestEmptyAnswerAtTheLimitIsAnOutputLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":""},"finish_reason":"length"}]}`))
	}))
	defer server.Close()

	llm := NewOpenAILLM(server.URL, "", "m", time.Second, 0)
	_, err := llm.Generate(context.Background(), GenerateRequest{})
	if !errors.Is(err, ErrOutputLimit) || !errors.Is(err, ErrInvalidResponse) {
		t.Fatalf("err = %v", err)
	}
	if got := ErrorCategory(err); got != "output_limit" {
		t.Fatalf("category = %q", got)
	}
}

func TestCanceledRequestDoesNotCountAgainstTheProvider(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer server.Close()
	defer close(release)

	llm := NewOpenAILLM(server.URL, "", "m", time.Minute, 2).WithResilience(1, time.Minute, 100)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)

	_, err := llm.Generate(ctx, GenerateRequest{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want canceled", err)
	}
	if !llm.breaker.Allow() {
		t.Fatal("a canceled request opened the circuit")
	}
}

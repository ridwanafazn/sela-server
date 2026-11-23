package ai

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestCircuitBreakerOpensAndRecovers(t *testing.T) {
	now := time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC)
	breaker := NewCircuitBreaker(2, time.Minute)
	breaker.now = func() time.Time { return now }

	breaker.Record(false)
	if !breaker.Allow() {
		t.Fatal("breaker opened before threshold")
	}
	breaker.Record(false)
	if breaker.Allow() {
		t.Fatal("breaker did not open at threshold")
	}

	now = now.Add(time.Minute)
	if !breaker.Allow() {
		t.Fatal("breaker did not allow a half-open probe")
	}
	breaker.Record(true)
	if !breaker.Allow() {
		t.Fatal("breaker did not close after success")
	}
}

func TestRetryBudgetRefills(t *testing.T) {
	now := time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC)
	budget := NewRetryBudget(2)
	budget.now = func() time.Time { return now }
	budget.lastRefill = now

	if !budget.Allow() || !budget.Allow() {
		t.Fatal("initial retry tokens were not available")
	}
	if budget.Allow() {
		t.Fatal("retry budget granted a third immediate retry")
	}

	now = now.Add(30 * time.Second)
	if !budget.Allow() {
		t.Fatal("retry budget did not refill")
	}
}

func TestOpenAICircuitOpenStopsRequests(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()

	provider := NewOpenAILLM(server.URL, "key", "model", time.Second, 0).
		WithResilience(1, time.Hour, 10)
	_, err := provider.Generate(t.Context(), GenerateRequest{
		Messages: []Message{{Role: RoleUser, Content: "hello"}},
	})
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("first error = %v, want unavailable", err)
	}
	_, err = provider.Generate(t.Context(), GenerateRequest{
		Messages: []Message{{Role: RoleUser, Content: "hello"}},
	})
	if !errors.Is(err, ErrCircuitOpen) {
		t.Fatalf("second error = %v, want circuit open", err)
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("provider requests = %d, want 1", got)
	}
}

func TestOpenAIRetryBudgetStopsRetries(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()

	provider := NewOpenAILLM(server.URL, "key", "model", time.Second, 2).
		WithResilience(100, time.Hour, 1)
	_, err := provider.Generate(t.Context(), GenerateRequest{
		Messages: []Message{{Role: RoleUser, Content: "hello"}},
	})
	if !errors.Is(err, ErrRetryBudget) {
		t.Fatalf("error = %v, want retry budget", err)
	}
	if got := hits.Load(); got != 2 {
		t.Fatalf("provider requests = %d, want 2", got)
	}
}

//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/journal"
	"github.com/ridwanafazn/sela-server/internal/platform/observability"
)

func TestMetricsEndpointAndRetrievalMetrics(t *testing.T) {
	router, db := newAPI(t, testConfig())
	ctx := context.Background()
	user := newTestUser(t, router)
	_ = mustCreateJournal(t, router, user.AccessToken, map[string]any{
		"content":    "A calm walk by the river helped me reset.",
		"entry_date": "2026-11-10",
	})

	conversation := mustCreateConversation(t, router, user.AccessToken, "Metrics")
	sent := sendMessageAPI(t, router, user.AccessToken, conversation.ID, uuid.NewString(), "I feel stuck with work and cannot focus.")
	if sent.Status != http.StatusOK {
		t.Fatalf("send message = %d: %s", sent.Status, sent.Body)
	}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("metrics status = %d", recorder.Code)
	}
	body := recorder.Body.String()
	for _, want := range []string{
		"http_requests_total",
		"http_request_duration_seconds_bucket",
		"generation_duration_seconds",
		"generation_context_coverage_total",
		"generation_citation_coverage_total",
		"ai_usage_events_total",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics body is missing %q", want)
		}
	}

	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/metrics/alerts", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("alerts status = %d", recorder.Code)
	}

	registry := observability.NewRegistry()
	repo := journal.NewRepository(db.Gorm)
	embeddingService := journal.NewEmbeddingService(
		repo,
		ai.NewFakeEmbedding(768),
		"fake-embedding-768",
		"fake",
		768,
		nil,
		testLogger(),
	)
	entry := mustCreateJournal(t, router, user.AccessToken, map[string]any{
		"content":    "I could not sleep well and kept thinking about work.",
		"entry_date": "2026-11-11",
	})
	if err := embeddingService.ProcessJournal(ctx, entry.ID); err != nil {
		t.Fatalf("process embedding: %v", err)
	}
	retrieval := journal.NewRetrievalService(
		repo,
		ai.NewFakeEmbedding(768),
		"fake-embedding-768",
		768,
		journal.DefaultChunkOptions().Version(),
		testLogger(),
	).WithMetrics(registry).WithCache(time.Minute, 10)
	for attempt := 0; attempt < 2; attempt++ {
		if _, err := retrieval.Retrieve(ctx, user.User.ID, "sleep work", 8); err != nil {
			t.Fatalf("retrieve: %v", err)
		}
	}
	if got := registry.CounterValue("retrieval_requests_total", observability.Labels{"kind": "journal"}); got < 1 {
		t.Errorf("retrieval requests = %f, want at least 1", got)
	}
	if got := registry.HistogramCount("retrieval_duration_seconds", observability.Labels{"kind": "journal"}); got < 1 {
		t.Errorf("retrieval duration observations = %d, want at least 1", got)
	}
	if got := registry.CounterValue("retrieval_cache_total", observability.Labels{"kind": "journal", "result": "hit"}); got != 1 {
		t.Errorf("retrieval cache hits = %f, want 1", got)
	}
}

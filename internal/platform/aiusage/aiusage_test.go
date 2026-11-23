package aiusage

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/ridwanafazn/sela-server/internal/platform/observability"
)

func TestRecordWritesMetricsWithoutDatabase(t *testing.T) {
	registry := observability.NewRegistry()
	service := NewService(nil, Prices{
		InputPerMillion:  1,
		OutputPerMillion: 2,
	}, Budgets{}, slog.New(slog.NewTextHandler(io.Discard, nil))).WithMetrics(registry)

	service.Record(context.Background(), Event{
		Operation:    OperationCompanion,
		Provider:     "openai-compatible",
		Model:        "test-model",
		InputTokens:  1_000_000,
		OutputTokens: 500_000,
		Latency:      time.Second,
		Success:      true,
	})
	service.Record(context.Background(), Event{
		Operation:     OperationCompanion,
		Provider:      "openai-compatible",
		Model:         "test-model",
		Latency:       2 * time.Second,
		Success:       false,
		ErrorCategory: "timeout",
	})

	if got := registry.CounterValue("ai_usage_events_total", nil); got != 2 {
		t.Errorf("usage events = %f, want 2", got)
	}
	if got := registry.CounterValue("ai_tokens_total", observability.Labels{"type": "input"}); got != 1_000_000 {
		t.Errorf("input tokens = %f, want 1000000", got)
	}
	if got := registry.CounterValue("ai_cost_usd_total", nil); got != 2 {
		t.Errorf("cost = %f, want 2", got)
	}
	if got := registry.CounterValue("provider_errors_total", nil); got != 1 {
		t.Errorf("provider errors = %f, want 1", got)
	}
	if got := registry.HistogramCount("provider_duration_seconds", nil); got != 2 {
		t.Errorf("provider latency observations = %d, want 2", got)
	}
}

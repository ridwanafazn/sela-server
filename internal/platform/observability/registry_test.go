package observability

import (
	"strings"
	"testing"
)

func TestRenderCounterAndHistogram(t *testing.T) {
	registry := NewRegistry()
	registry.IncCounter("http_requests_total", Labels{"route": "/health", "method": "GET", "status": "200", "status_class": "2xx"}, 2)
	registry.ObserveHistogram("http_request_duration_seconds", Labels{"route": "/health"}, 0.02, HTTPDurationBuckets)

	rendered := registry.Render()
	for _, want := range []string{
		"# TYPE http_requests_total counter",
		`http_requests_total{method="GET",route="/health",status="200",status_class="2xx"} 2`,
		"# TYPE http_request_duration_seconds histogram",
		`http_request_duration_seconds_bucket{le="0.025",route="/health"} 1`,
		`http_request_duration_seconds_count{route="/health"} 1`,
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("render is missing %q:\n%s", want, rendered)
		}
	}
}

func TestCounterValueFiltersAndQuantile(t *testing.T) {
	registry := NewRegistry()
	registry.IncCounter("requests_total", Labels{"kind": "journal", "outcome": "empty"}, 1)
	registry.IncCounter("requests_total", Labels{"kind": "journal", "outcome": "success"}, 3)
	if got := registry.CounterValue("requests_total", Labels{"kind": "journal"}); got != 4 {
		t.Fatalf("counter = %f, want 4", got)
	}
	for _, value := range []float64{0.01, 0.02, 0.03, 0.04, 0.2} {
		registry.ObserveHistogram("latency_seconds", Labels{"kind": "journal"}, value, RetrievalDurationBuckets)
	}
	if got := registry.HistogramCount("latency_seconds", Labels{"kind": "journal"}); got != 5 {
		t.Fatalf("histogram count = %d, want 5", got)
	}
	if got := registry.HistogramQuantile("latency_seconds", 0.95, Labels{"kind": "journal"}); got < 0.2 {
		t.Fatalf("p95 = %f, want >= 0.2", got)
	}
}

func TestAlertRulesFireOnSimulatedFailures(t *testing.T) {
	registry := NewRegistry()
	for index := 0; index < 20; index++ {
		registry.IncCounter("http_requests_total", Labels{"status_class": "5xx"}, 1)
		registry.ObserveHistogram("http_request_duration_seconds", Labels{"route_class": "api"}, 2, HTTPDurationBuckets)
	}
	for index := 0; index < 10; index++ {
		registry.ObserveHistogram("retrieval_duration_seconds", Labels{"kind": "journal"}, 1.2, RetrievalDurationBuckets)
	}
	registry.IncCounter("retrieval_requests_total", Labels{"kind": "journal", "outcome": "empty"}, 5)
	registry.IncCounter("retrieval_requests_total", Labels{"kind": "journal", "outcome": "success"}, 5)
	registry.IncCounter("ai_usage_events_total", Labels{"success": "false"}, 5)
	registry.IncCounter("ai_usage_events_total", Labels{"success": "true"}, 5)
	for index := 0; index < 10; index++ {
		registry.ObserveHistogram("provider_duration_seconds", Labels{"operation": "companion"}, 20, GenerationDurationBuckets)
	}

	alerts := Evaluate(registry)
	found := make(map[string]bool, len(alerts))
	for _, alert := range alerts {
		found[alert.Name] = true
	}
	for _, want := range []string{
		"SelaHighHTTPErrorRate",
		"SelaHighHTTPP95",
		"SelaHighRetrievalP95",
		"SelaHighEmptyRetrieval",
		"SelaHighProviderErrorRate",
		"SelaHighGenerationP95",
	} {
		if !found[want] {
			t.Errorf("alert %s did not fire; got %+v", want, alerts)
		}
	}
}

func TestAlertRulesDoNotFireBelowMinimumSamples(t *testing.T) {
	registry := NewRegistry()
	registry.IncCounter("http_requests_total", Labels{"status_class": "5xx"}, 1)
	if alerts := Evaluate(registry); len(alerts) != 0 {
		t.Fatalf("alerts fired without enough samples: %+v", alerts)
	}
}

func TestValidateRules(t *testing.T) {
	if err := ValidateRules(DefaultRules()); err != nil {
		t.Fatalf("default rules are invalid: %v", err)
	}
}

package observability

import (
	"fmt"
	"time"
)

// SLO targets are documented in docs/backend/26-observability-and-slo.md.
const (
	AvailabilityTarget   = 0.995
	ErrorBudget          = 1 - AvailabilityTarget
	HTTPP95Target        = time.Second
	RetrievalP95Target   = 500 * time.Millisecond
	GenerationP95Target  = 15 * time.Second
	HTTPErrorRateTarget  = 0.05
	EmptyRetrievalTarget = 0.20
	ProviderErrorTarget  = 0.05
)

// Alert is a firing or resolved operational alert.
type Alert struct {
	Name      string  `json:"name"`
	Severity  string  `json:"severity"`
	Summary   string  `json:"summary"`
	Value     float64 `json:"value"`
	Threshold float64 `json:"threshold"`
	Firing    bool    `json:"firing"`
}

// Rule evaluates one alert condition against the in-process registry.
type Rule struct {
	Name      string
	Severity  string
	Summary   string
	Threshold float64
	Evaluate  func(*Registry) (value float64, ok bool)
}

// DefaultRules returns the staging alert rules. Prometheus rules in
// ops/prometheus/alerts.yml mirror these conditions for production.
func DefaultRules() []Rule {
	return []Rule{
		{
			Name:      "SelaHighHTTPErrorRate",
			Severity:  "critical",
			Summary:   "HTTP 5xx rate exceeds 5%",
			Threshold: HTTPErrorRateTarget,
			Evaluate: func(r *Registry) (float64, bool) {
				total := r.CounterValue("http_requests_total", nil)
				if total < 20 {
					return 0, false
				}
				errors := r.CounterValue("http_requests_total", Labels{"status_class": "5xx"})
				value := errors / total
				return value, value > HTTPErrorRateTarget
			},
		},
		{
			Name:      "SelaHighHTTPP95",
			Severity:  "warning",
			Summary:   "HTTP p95 latency exceeds 1s",
			Threshold: HTTPP95Target.Seconds(),
			Evaluate: func(r *Registry) (float64, bool) {
				filters := Labels{"route_class": "api"}
				count := r.HistogramCount("http_request_duration_seconds", filters)
				if count < 20 {
					return 0, false
				}
				value := r.HistogramQuantile("http_request_duration_seconds", 0.95, filters)
				return value, value > HTTPP95Target.Seconds()
			},
		},
		{
			Name:      "SelaHighRetrievalP95",
			Severity:  "warning",
			Summary:   "Journal retrieval p95 exceeds 500ms",
			Threshold: RetrievalP95Target.Seconds(),
			Evaluate: func(r *Registry) (float64, bool) {
				filters := Labels{"kind": "journal"}
				count := r.HistogramCount("retrieval_duration_seconds", filters)
				if count < 10 {
					return 0, false
				}
				value := r.HistogramQuantile("retrieval_duration_seconds", 0.95, filters)
				return value, value > RetrievalP95Target.Seconds()
			},
		},
		{
			Name:      "SelaHighEmptyRetrieval",
			Severity:  "warning",
			Summary:   "Journal retrieval returns empty context too often",
			Threshold: EmptyRetrievalTarget,
			Evaluate: func(r *Registry) (float64, bool) {
				total := r.CounterValue("retrieval_requests_total", Labels{"kind": "journal"})
				if total < 10 {
					return 0, false
				}
				empty := r.CounterValue("retrieval_requests_total", Labels{"kind": "journal", "outcome": "empty"})
				value := empty / total
				return value, value > EmptyRetrievalTarget
			},
		},
		{
			Name:      "SelaHighProviderErrorRate",
			Severity:  "critical",
			Summary:   "AI provider error rate exceeds 5%",
			Threshold: ProviderErrorTarget,
			Evaluate: func(r *Registry) (float64, bool) {
				total := r.CounterValue("ai_usage_events_total", nil)
				if total < 10 {
					return 0, false
				}
				errors := r.CounterValue("ai_usage_events_total", Labels{"success": "false"})
				value := errors / total
				return value, value > ProviderErrorTarget
			},
		},
		{
			Name:      "SelaHighGenerationP95",
			Severity:  "warning",
			Summary:   "Companion generation p95 exceeds 15s",
			Threshold: GenerationP95Target.Seconds(),
			Evaluate: func(r *Registry) (float64, bool) {
				filters := Labels{"operation": "companion"}
				count := r.HistogramCount("provider_duration_seconds", filters)
				if count < 10 {
					return 0, false
				}
				value := r.HistogramQuantile("provider_duration_seconds", 0.95, filters)
				return value, value > GenerationP95Target.Seconds()
			},
		},
	}
}

// Evaluate returns only firing alerts.
func Evaluate(r *Registry) []Alert {
	alerts := make([]Alert, 0)
	for _, rule := range DefaultRules() {
		value, firing := rule.Evaluate(r)
		if !firing {
			continue
		}
		alerts = append(alerts, Alert{
			Name:      rule.Name,
			Severity:  rule.Severity,
			Summary:   rule.Summary,
			Value:     value,
			Threshold: rule.Threshold,
			Firing:    true,
		})
	}
	return alerts
}

// ValidateRules fails when a rule is malformed. It is used by tests.
func ValidateRules(rules []Rule) error {
	for _, rule := range rules {
		if rule.Name == "" || rule.Severity == "" || rule.Evaluate == nil {
			return fmt.Errorf("invalid alert rule: %+v", rule)
		}
	}
	return nil
}

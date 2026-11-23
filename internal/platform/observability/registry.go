// Package observability provides a small, dependency-free metrics registry
// and alert evaluator. It exposes Prometheus text format without requiring a
// Prometheus client library.
package observability

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Labels are metric label key-value pairs.
type Labels map[string]string

// Common histogram buckets.
var (
	HTTPDurationBuckets       = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}
	RetrievalDurationBuckets  = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5}
	GenerationDurationBuckets = []float64{0.1, 0.25, 0.5, 1, 2, 5, 10, 20, 30, 60}
	CountBuckets              = []float64{0, 1, 2, 5, 10, 20, 30, 50, 100}
)

type counterSample struct {
	labels Labels
	value  float64
}

type gaugeSample struct {
	labels Labels
	value  float64
}

type histogramSample struct {
	labels  Labels
	buckets []float64
	counts  []uint64
	sum     float64
	count   uint64
}

// Registry is an in-process metrics registry.
type Registry struct {
	mu         sync.Mutex
	counters   map[string][]*counterSample
	gauges     map[string][]*gaugeSample
	histograms map[string][]*histogramSample
}

// NewRegistry creates an empty registry.
func NewRegistry() *Registry {
	return &Registry{
		counters:   make(map[string][]*counterSample),
		gauges:     make(map[string][]*gaugeSample),
		histograms: make(map[string][]*histogramSample),
	}
}

// IncCounter adds delta to a counter sample.
func (r *Registry) IncCounter(name string, labels Labels, delta float64) {
	if r == nil || name == "" {
		return
	}
	if delta == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, sample := range r.counters[name] {
		if sameLabels(sample.labels, labels) {
			sample.value += delta
			return
		}
	}
	r.counters[name] = append(r.counters[name], &counterSample{
		labels: cloneLabels(labels),
		value:  delta,
	})
}

// SetGauge sets a gauge sample.
func (r *Registry) SetGauge(name string, labels Labels, value float64) {
	if r == nil || name == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, sample := range r.gauges[name] {
		if sameLabels(sample.labels, labels) {
			sample.value = value
			return
		}
	}
	r.gauges[name] = append(r.gauges[name], &gaugeSample{
		labels: cloneLabels(labels),
		value:  value,
	})
}

// ObserveHistogram records one observation.
func (r *Registry) ObserveHistogram(name string, labels Labels, value float64, buckets []float64) {
	if r == nil || name == "" {
		return
	}
	if len(buckets) == 0 {
		buckets = HTTPDurationBuckets
	}
	sorted := append([]float64(nil), buckets...)
	sort.Float64s(sorted)

	r.mu.Lock()
	defer r.mu.Unlock()
	var sample *histogramSample
	for _, candidate := range r.histograms[name] {
		if sameLabels(candidate.labels, labels) {
			sample = candidate
			break
		}
	}
	if sample == nil {
		sample = &histogramSample{
			labels:  cloneLabels(labels),
			buckets: sorted,
			counts:  make([]uint64, len(sorted)+1),
		}
		r.histograms[name] = append(r.histograms[name], sample)
	}
	sample.count++
	sample.sum += value
	for index, bucket := range sample.buckets {
		if value <= bucket {
			sample.counts[index]++
		}
	}
	sample.counts[len(sample.buckets)]++
}

// CounterValue sums counters matching all filter labels.
func (r *Registry) CounterValue(name string, filters Labels) float64 {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	total := 0.0
	for _, sample := range r.counters[name] {
		if matches(sample.labels, filters) {
			total += sample.value
		}
	}
	return total
}

// HistogramCount sums histogram observations matching all filter labels.
func (r *Registry) HistogramCount(name string, filters Labels) uint64 {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	var total uint64
	for _, sample := range r.histograms[name] {
		if matches(sample.labels, filters) {
			total += sample.count
		}
	}
	return total
}

// HistogramQuantile estimates a quantile by merging matching histograms.
// It returns 0 when no observations exist.
func (r *Registry) HistogramQuantile(name string, quantile float64, filters Labels) float64 {
	if r == nil {
		return 0
	}
	if quantile < 0 {
		quantile = 0
	}
	if quantile > 1 {
		quantile = 1
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	var (
		buckets []float64
		counts  []uint64
		total   uint64
	)
	for _, sample := range r.histograms[name] {
		if !matches(sample.labels, filters) {
			continue
		}
		if buckets == nil {
			buckets = sample.buckets
			counts = make([]uint64, len(buckets)+1)
		}
		total += sample.count
		for index, count := range sample.counts {
			counts[index] += count
		}
	}
	if total == 0 {
		return 0
	}
	target := quantile * float64(total)
	for index, bucket := range buckets {
		if float64(counts[index]) >= target {
			return bucket
		}
	}
	return buckets[len(buckets)-1]
}

// Render writes all metrics in Prometheus text exposition format.
func (r *Registry) Render() string {
	if r == nil {
		return ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	var builder strings.Builder
	counterNames := sortedKeys(r.counters)
	for _, name := range counterNames {
		fmt.Fprintf(&builder, "# TYPE %s counter\n", name)
		for _, sample := range r.counters[name] {
			fmt.Fprintf(&builder, "%s%s %s\n", name, renderLabels(sample.labels), formatFloat(sample.value))
		}
	}
	gaugeNames := sortedKeys(r.gauges)
	for _, name := range gaugeNames {
		fmt.Fprintf(&builder, "# TYPE %s gauge\n", name)
		for _, sample := range r.gauges[name] {
			fmt.Fprintf(&builder, "%s%s %s\n", name, renderLabels(sample.labels), formatFloat(sample.value))
		}
	}
	histogramNames := sortedKeys(r.histograms)
	for _, name := range histogramNames {
		fmt.Fprintf(&builder, "# TYPE %s histogram\n", name)
		for _, sample := range r.histograms[name] {
			for index, bucket := range sample.buckets {
				fmt.Fprintf(&builder, "%s_bucket%s %d\n",
					name,
					renderLabelsWith(sample.labels, "le", formatFloat(bucket)),
					sample.counts[index],
				)
			}
			fmt.Fprintf(&builder, "%s_bucket%s %d\n",
				name,
				renderLabelsWith(sample.labels, "le", "+Inf"),
				sample.counts[len(sample.buckets)],
			)
			fmt.Fprintf(&builder, "%s_sum%s %s\n", name, renderLabels(sample.labels), formatFloat(sample.sum))
			fmt.Fprintf(&builder, "%s_count%s %d\n", name, renderLabels(sample.labels), sample.count)
		}
	}
	return builder.String()
}

func sortedKeys[T any](values map[string][]*T) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sameLabels(left, right Labels) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		if right[key] != value {
			return false
		}
	}
	return true
}

func matches(labels, filters Labels) bool {
	for key, value := range filters {
		if labels[key] != value {
			return false
		}
	}
	return true
}

func cloneLabels(labels Labels) Labels {
	cloned := make(Labels, len(labels))
	for key, value := range labels {
		cloned[key] = value
	}
	return cloned
}

func renderLabels(labels Labels) string {
	return renderLabelsWith(labels, "", "")
}

func renderLabelsWith(labels Labels, extraKey, extraValue string) string {
	if len(labels) == 0 && extraKey == "" {
		return ""
	}
	keys := make([]string, 0, len(labels)+1)
	for key := range labels {
		keys = append(keys, key)
	}
	if extraKey != "" {
		keys = append(keys, extraKey)
	}
	sort.Strings(keys)

	var builder strings.Builder
	builder.WriteByte('{')
	first := true
	for _, key := range keys {
		value := labels[key]
		if key == extraKey && extraKey != "" {
			value = extraValue
		}
		if !first {
			builder.WriteByte(',')
		}
		first = false
		fmt.Fprintf(&builder, `%s="%s"`, key, escapeLabel(value))
	}
	builder.WriteByte('}')
	return builder.String()
}

func escapeLabel(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `"`, `\"`)
	value = strings.ReplaceAll(value, "\n", `\n`)
	return value
}

func formatFloat(value float64) string {
	return strconv.FormatFloat(value, 'g', -1, 64)
}

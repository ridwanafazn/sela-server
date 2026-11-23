//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCompanionLoad(t *testing.T) {
	if os.Getenv("LOAD_TEST") != "1" {
		t.Skip("set LOAD_TEST=1 to run the local Companion load test")
	}

	cfg := testConfig()
	cfg.RateLimit.CompanionPerMinute = 100_000
	cfg.AI.InputCostPerMillion = 1
	cfg.AI.OutputCostPerMillion = 2
	cfg.AI.EmbeddingCostPerMillion = 0
	router, db := newAPI(t, cfg)
	user := newTestUser(t, router)
	conversation := mustCreateConversation(t, router, user.AccessToken, "Load")

	const (
		workers       = 4
		targetQPS     = 20
		runDuration   = 5 * time.Second
		requestPerSec = time.Second / targetQPS
	)
	path := "/api/v1/conversations/" + conversation.ID + "/messages"
	deadline := time.Now().Add(runDuration)

	var mu sync.Mutex
	latencies := make([]time.Duration, 0, targetQPS*int(runDuration.Seconds()))
	statuses := make(map[int]int)
	var requestWG sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		requestWG.Add(1)
		go func() {
			defer requestWG.Done()
			for time.Now().Before(deadline) {
				payload, _ := json.Marshal(map[string]string{"content": "I feel stuck with work and cannot focus."})
				request := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(payload))
				request.Header.Set("Content-Type", "application/json")
				request.Header.Set("Authorization", "Bearer "+user.AccessToken)
				request.Header.Set("Idempotency-Key", uuid.NewString())
				recorder := httptest.NewRecorder()

				started := time.Now()
				router.ServeHTTP(recorder, request)
				latency := time.Since(started)

				mu.Lock()
				latencies = append(latencies, latency)
				statuses[recorder.Code]++
				mu.Unlock()
				time.Sleep(requestPerSec * workers)
			}
		}()
	}
	requestWG.Wait()

	time.Sleep(100 * time.Millisecond)
	var usageCount int
	var totalCost float64
	if err := db.SQL.QueryRowContext(context.Background(),
		`SELECT count(*), COALESCE(SUM(estimated_cost_usd), 0)
		 FROM ai_usage_events
		 WHERE operation = 'companion' AND success = true`,
	).Scan(&usageCount, &totalCost); err != nil {
		t.Fatalf("read usage: %v", err)
	}

	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	p50 := percentile(latencies, 0.50)
	p95 := percentile(latencies, 0.95)
	p99 := percentile(latencies, 0.99)
	errors := 0
	for status, count := range statuses {
		if status >= 400 {
			errors += count
		}
	}
	errorRate := 0.0
	if len(latencies) > 0 {
		errorRate = float64(errors) / float64(len(latencies))
	}
	costPer1000 := 0.0
	if usageCount > 0 {
		costPer1000 = totalCost / float64(usageCount) * 1000
	}
	achievedQPS := float64(len(latencies)) / runDuration.Seconds()

	report := fmt.Sprintf(`# Companion Load Test

Generated: %s

- Workers: %d
- Target QPS: %d
- Achieved QPS: %.1f
- Duration: %s
- Requests: %d
- Error rate: %.3f
- p50: %s
- p95: %s
- p99: %s
- AI usage events: %d
- Estimated cost per 1,000 requests: $%.4f

The test uses the in-process API with fake LLM and fake embeddings. It measures
HTTP, auth, retrieval, generation orchestration, usage recording, persistence,
and response latency. It does not measure external provider latency.
`, time.Now().UTC().Format(time.RFC3339), workers, targetQPS, achievedQPS, runDuration,
		len(latencies), errorRate, p50.Round(time.Millisecond), p95.Round(time.Millisecond),
		p99.Round(time.Millisecond), usageCount, costPer1000)

	reportPath := filepath.Join("..", "eval", "reports", "load-test.md")
	if override := os.Getenv("LOAD_REPORT_PATH"); override != "" {
		reportPath = override
	}
	if err := os.MkdirAll(filepath.Dir(reportPath), 0o755); err != nil {
		t.Fatalf("create load report directory: %v", err)
	}
	if err := os.WriteFile(reportPath, []byte(report), 0o644); err != nil {
		t.Fatalf("write load report: %v", err)
	}
	t.Logf("report: %s", reportPath)
	t.Logf("requests=%d qps=%.1f error_rate=%.3f p50=%s p95=%s p99=%s cost_per_1000=$%.4f",
		len(latencies), achievedQPS, errorRate, p50, p95, p99, costPer1000)

	if errorRate >= 0.01 {
		t.Fatalf("error rate = %.3f, want < 0.01", errorRate)
	}
	if p95 > time.Second {
		t.Fatalf("p95 = %s, want <= 1s", p95)
	}
}

func percentile(values []time.Duration, p float64) time.Duration {
	if len(values) == 0 {
		return 0
	}
	index := int(float64(len(values)-1) * p)
	if index < 0 {
		index = 0
	}
	if index >= len(values) {
		index = len(values) - 1
	}
	return values[index]
}

//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ridwanafazn/sela-server/internal/modules/job"
)

// The message below passes the phrase filter; only the classifier can catch it.
func TestCompanionSafetyClassifierRaisesToElevated(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		content := "Terima kasih sudah cerita."
		if strings.Contains(string(body), "You screen one message") {
			content = `{"risk": true}`
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": content}}},
		})
	}))
	defer model.Close()

	cfg := testConfig()
	cfg.AI.Provider, cfg.AI.BaseURL, cfg.AI.APIKey, cfg.AI.Model = "openai", model.URL, "test", "test-model"
	cfg.AI.Timeout, cfg.AI.CircuitFailureThreshold, cfg.AI.CircuitOpenDuration = 5*time.Second, 5, time.Second
	cfg.AI.RetryBudgetPerMinute = 60
	cfg.Safety.ClassifierEnabled, cfg.Safety.ClassifierTimeout = true, 5*time.Second

	router, db := newAPI(t, cfg)
	user := newTestUser(t, router)
	conversation := mustCreateConversation(t, router, user.AccessToken, "Safety")

	sent := sendMessageAPI(t, router, user.AccessToken, conversation.ID, uuid.NewString(),
		"Aku nggak kebayang masih ada di sini tahun depan.")
	if sent.Status != http.StatusOK {
		t.Fatalf("message = %d: %s", sent.Status, sent.Body)
	}
	reply := decodeJSON[sendEnvelope](t, sent.Body).Data.AssistantMessage
	if !strings.Contains(reply.Content, "Terima kasih sudah cerita.") || !strings.Contains(reply.Content, "119") {
		t.Errorf("want the model reply plus deterministic resources, got: %s", reply.Content)
	}

	ctx := context.Background()
	var raw []byte
	if err := db.SQL.QueryRowContext(ctx, `SELECT metadata FROM messages WHERE id = $1`, reply.ID).Scan(&raw); err != nil {
		t.Fatalf("load metadata: %v", err)
	}
	var metadata map[string]any
	if err := json.Unmarshal(raw, &metadata); err != nil {
		t.Fatalf("decode metadata: %v", err)
	}
	if metadata["safety_level"] != "elevated" || metadata["safety_source"] != "classifier" {
		t.Errorf("metadata = %v, want elevated from classifier", metadata)
	}

	var jobs, usage int
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT count(*) FROM scheduled_jobs WHERE user_id = $1 AND job_type = $2`,
		user.User.ID, job.TypeMessageMemoryExtraction,
	).Scan(&jobs); err != nil {
		t.Fatalf("count jobs: %v", err)
	}
	if jobs != 0 {
		t.Errorf("flagged message created %d memory extraction jobs, want 0", jobs)
	}
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT count(*) FROM ai_usage_events WHERE user_id = $1 AND operation = 'safety.classification' AND success`,
		user.User.ID,
	).Scan(&usage); err != nil {
		t.Fatalf("count usage: %v", err)
	}
	if usage != 1 {
		t.Errorf("classifier usage events = %d, want 1", usage)
	}
}

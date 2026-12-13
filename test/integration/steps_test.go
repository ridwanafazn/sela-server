//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/ridwanafazn/sela-server/internal/modules/insight"
	"github.com/ridwanafazn/sela-server/internal/platform/safety"
)

type stepEnvelope struct {
	Data struct {
		ID     string  `json:"id"`
		Text   string  `json:"text"`
		Status string  `json:"status"`
		Note   *string `json:"note"`
		Due    bool    `json:"due"`
	} `json:"data"`
}

func TestStepsAreKeptAskedAboutAndPrivate(t *testing.T) {
	router, db := newAPI(t, testConfig())
	user := newTestUser(t, router)
	stranger := newTestUser(t, router)
	send := func(method, path, token string, body any, want int) []byte {
		t.Helper()
		result := do(t, router, method, "/api/v1"+path, requestOptions{token: token, body: body})
		if result.Status != want {
			t.Fatalf("%s %s = %d, want %d: %s", method, path, result.Status, want, result.Body)
		}
		return result.Body
	}

	const text = "Taruh HP di luar kamar mulai jam 22.00."
	step := decodeJSON[stepEnvelope](t, send(http.MethodPost, "/steps", user.AccessToken,
		map[string]any{"text": text}, http.StatusCreated)).Data
	if step.Status != "open" || step.Due {
		t.Fatalf("new step = %+v", step)
	}
	// Saving the same suggestion twice keeps one.
	again := decodeJSON[stepEnvelope](t, send(http.MethodPost, "/steps", user.AccessToken,
		map[string]any{"text": "  " + strings.ToUpper(text)}, http.StatusOK)).Data
	if again.ID != step.ID {
		t.Fatalf("duplicate step %s, want %s", again.ID, step.ID)
	}

	if _, err := db.SQL.ExecContext(context.Background(),
		`UPDATE steps SET check_in_at = now() - interval '1 hour' WHERE id = $1`, step.ID); err != nil {
		t.Fatal(err)
	}
	list := decodeJSON[struct {
		Data []struct {
			Due bool `json:"due"`
		} `json:"data"`
	}](t, send(http.MethodGet, "/steps", user.AccessToken, nil, http.StatusOK)).Data
	if len(list) != 1 || !list[0].Due {
		t.Fatalf("list = %+v, want one due step", list)
	}
	later := decodeJSON[stepEnvelope](t, send(http.MethodPatch, "/steps/"+step.ID, user.AccessToken,
		map[string]any{"later": true}, http.StatusOK)).Data
	if later.Due || later.Status != "open" {
		t.Fatalf("after later = %+v", later)
	}

	// Another person cannot see, change, or delete it.
	send(http.MethodPatch, "/steps/"+step.ID, stranger.AccessToken, map[string]any{"status": "done"}, http.StatusNotFound)
	send(http.MethodDelete, "/steps/"+step.ID, stranger.AccessToken, nil, http.StatusNotFound)
	if other := send(http.MethodGet, "/steps", stranger.AccessToken, nil, http.StatusOK); strings.Contains(string(other), step.ID) {
		t.Fatalf("stranger sees the step: %s", other)
	}

	done := decodeJSON[stepEnvelope](t, send(http.MethodPatch, "/steps/"+step.ID, user.AccessToken,
		map[string]any{"status": "done", "note": "Berhasil dua malam."}, http.StatusOK)).Data
	if done.Status != "done" || done.Note == nil || done.Due {
		t.Fatalf("done step = %+v", done)
	}
	if export := send(http.MethodGet, "/me/export", user.AccessToken, nil, http.StatusOK); !strings.Contains(string(export), "Berhasil dua malam.") {
		t.Fatal("the export does not hold the step")
	}
	send(http.MethodDelete, "/steps/"+step.ID, user.AccessToken, nil, http.StatusNoContent)
}

func TestInsightSuggestsEffortsAndReadsWhatCameBefore(t *testing.T) {
	router, db := newAPI(t, testConfig())
	user := newTestUser(t, router)
	token := user.AccessToken
	first := mustCreateJournal(t, router, token, map[string]any{
		"content": "I could not sleep well because of work.", "entry_date": "2026-11-10",
	})
	second := mustCreateJournal(t, router, token, map[string]any{
		"content": "I want to protect my evenings from work.", "entry_date": "2026-11-12",
	})

	var reply map[string]any
	if err := json.Unmarshal([]byte(insightReply([]string{first.ID, second.ID}, 0.72)), &reply); err != nil {
		t.Fatal(err)
	}
	const effort = "Close the laptop at nine tonight."
	// A malformed item is dropped, not the whole insight.
	reply["efforts"] = []any{effort, 7, ""}
	encoded, err := json.Marshal(reply)
	if err != nil {
		t.Fatal(err)
	}
	llm := &insightCaptureLLM{reply: string(encoded)}
	safetyService, err := safety.NewService("")
	if err != nil {
		t.Fatal(err)
	}
	generation := insight.NewGenerationService(insight.NewRepository(db.Gorm), llm, "fake-chat", "fake", nil, testLogger()).
		WithHelpContacts(safetyService)
	payload := insight.JobPayload{
		Period: "custom", StartDate: "2026-11-01", EndDate: "2026-11-30",
		GenerationType: insight.GenerationOnDemand,
	}

	created, err := generation.Process(context.Background(), uuid.NewString(), user.User.ID, payload)
	if err != nil || created.InsightID == nil {
		t.Fatalf("first insight = %+v, %v", created, err)
	}
	detail := decodeJSON[struct {
		Data struct {
			Efforts []string `json:"efforts"`
		} `json:"data"`
	}](t, do(t, router, http.MethodGet, "/api/v1/insights/"+*created.InsightID, requestOptions{token: token}).Body).Data
	if len(detail.Efforts) != 1 || detail.Efforts[0] != effort {
		t.Fatalf("efforts = %q", detail.Efforts)
	}
	if !strings.Contains(llm.system, "119") {
		t.Error("the prompt has no help number")
	}

	saved := do(t, router, http.MethodPost, "/api/v1/steps", requestOptions{token: token, body: map[string]any{
		"text": effort, "insight_id": *created.InsightID,
	}})
	if saved.Status != http.StatusCreated {
		t.Fatalf("save the effort = %d: %s", saved.Status, saved.Body)
	}
	rejected := do(t, router, http.MethodPost, "/api/v1/insights/"+*created.InsightID+"/feedback", requestOptions{
		token: token, body: map[string]any{"action": "reject", "note": "That is not why."},
	})
	if rejected.Status != http.StatusOK {
		t.Fatalf("reject = %d: %s", rejected.Status, rejected.Body)
	}
	if _, err := generation.Process(context.Background(), uuid.NewString(), user.User.ID, payload); err != nil {
		t.Fatalf("second insight: %v", err)
	}
	for _, want := range []string{"A recurring work pattern", "suggested: " + effort, "| open | " + effort, "feedback: rejected", "their note: That is not why."} {
		if !strings.Contains(llm.system, want) {
			t.Errorf("second prompt is missing %q", want)
		}
	}
}

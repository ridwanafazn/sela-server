//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/conversation"
	"github.com/ridwanafazn/sela-server/internal/modules/insight"
	"github.com/ridwanafazn/sela-server/internal/modules/journal"
	"github.com/ridwanafazn/sela-server/internal/modules/memory"
	"github.com/ridwanafazn/sela-server/internal/modules/privacy"
	"github.com/ridwanafazn/sela-server/internal/modules/tracker"
)

type privacyBody struct {
	Data struct {
		AIContextMode         string `json:"ai_context_mode"`
		TrackerContextEnabled bool   `json:"tracker_context_enabled"`
	} `json:"data"`
}

func TestTrackerContextIsOffUntilTheUserTurnsItOn(t *testing.T) {
	router, _ := newAPI(t, testConfig())
	token := newTestUser(t, router).AccessToken

	got := decodeJSON[privacyBody](t, trackerCall(t, router, http.MethodGet, "/me/privacy", token, nil, http.StatusOK).Body)
	if got.Data.TrackerContextEnabled {
		t.Fatal("tracker context is on by default")
	}

	on := decodeJSON[privacyBody](t, trackerCall(t, router, http.MethodPut, "/me/privacy", token,
		map[string]any{"tracker_context_enabled": true}, http.StatusOK).Body)
	if !on.Data.TrackerContextEnabled {
		t.Fatal("the switch did not turn on")
	}
	// Another field alone must not turn it off.
	other := decodeJSON[privacyBody](t, trackerCall(t, router, http.MethodPut, "/me/privacy", token,
		map[string]any{"memory_extraction_enabled": false}, http.StatusOK).Body)
	if !other.Data.TrackerContextEnabled {
		t.Fatal("an unrelated update turned the switch off")
	}
	off := decodeJSON[privacyBody](t, trackerCall(t, router, http.MethodPut, "/me/privacy", token,
		map[string]any{"tracker_context_enabled": false}, http.StatusOK).Body)
	if off.Data.TrackerContextEnabled {
		t.Fatal("the switch did not turn off")
	}
}

func TestCompanionReadsTrackersOnlyWhenAllowed(t *testing.T) {
	router, db := newAPI(t, testConfig())
	ctx := context.Background()
	user := newTestUser(t, router)
	token := user.AccessToken

	const marker = "TRACKER_PRIVACY_MARKER"
	trackerCall(t, router, http.MethodPost, "/trackers", token, map[string]any{
		"id": uuid.NewString(), "kind": "other", "name": marker, "goal": "quit", "started_at": daysAgo(8),
	}, http.StatusCreated)

	privacyService := privacy.NewService(privacy.NewRepository(db.Gorm), testLogger())
	trackerService := tracker.NewService(tracker.NewRepository(db.Gorm), testLogger()).WithContextGate(privacyService)
	llm := &captureLLM{}
	service := conversation.NewService(
		conversation.NewRepository(db.Gorm),
		journal.NewRetrievalService(
			journal.NewRepository(db.Gorm), ai.NewFakeEmbedding(768), "fake-embedding-768", 768,
			journal.DefaultChunkOptions().Version(), testLogger(),
		),
		memory.NewService(memory.NewRepository(db.Gorm), testLogger()),
		nil, nil, nil, "fake", llm, nil, conversation.Limits{}, "fake-chat", testLogger(),
	).WithPrivacy(privacyService).WithTrackers(trackerService)

	conv, err := service.CreateConversation(ctx, user.User.ID, nil)
	if err != nil {
		t.Fatalf("create conversation: %v", err)
	}
	ask := func() string {
		t.Helper()
		if _, err := service.SendMessage(ctx, user.User.ID, conv.ID, uuid.NewString(), "How was my week?"); err != nil {
			t.Fatalf("send message: %v", err)
		}
		return llm.system
	}
	setPrivacy := func(body map[string]any) {
		t.Helper()
		trackerCall(t, router, http.MethodPut, "/me/privacy", token, body, http.StatusOK)
	}

	if system := ask(); strings.Contains(system, marker) {
		t.Fatal("the Companion read a tracker the user never shared")
	}

	setPrivacy(map[string]any{"tracker_context_enabled": true})
	system := ask()
	if !strings.Contains(system, marker) || !strings.Contains(system, "<habit_trackers>") {
		t.Fatalf("the Companion did not read an allowed tracker:\n%s", system)
	}
	if strings.Contains(system, "note:") {
		t.Fatal("a note reached the prompt")
	}

	// Personal context off overrides the tracker switch.
	setPrivacy(map[string]any{"ai_context_mode": "none"})
	if system := ask(); strings.Contains(system, marker) {
		t.Fatal("mode none did not stop the tracker context")
	}

	setPrivacy(map[string]any{"ai_context_mode": "journals", "tracker_context_enabled": false})
	if system := ask(); strings.Contains(system, marker) {
		t.Fatal("turning the switch off did not stop the tracker context")
	}
}

func TestTrackerContextExportCarriesTheSwitch(t *testing.T) {
	router, _ := newAPI(t, testConfig())
	token := newTestUser(t, router).AccessToken
	trackerCall(t, router, http.MethodPut, "/me/privacy", token, map[string]any{"tracker_context_enabled": true}, http.StatusOK)

	export := trackerCall(t, router, http.MethodGet, "/me/export", token, nil, http.StatusOK)
	if !strings.Contains(string(export.Body), "tracker_context_enabled") {
		t.Fatal("the export does not carry the tracker switch")
	}
}

// insightCaptureLLM answers every insight request with a valid insight that
// cites the given journals, and keeps the system prompt it was sent.
type insightCaptureLLM struct {
	reply  string
	calls  int
	system string
}

func (c *insightCaptureLLM) Generate(_ context.Context, request ai.GenerateRequest) (*ai.GenerateResponse, error) {
	c.calls++
	c.system = request.System
	return &ai.GenerateResponse{
		Content:      c.reply,
		Model:        "fake-chat",
		FinishReason: "stop",
		Usage:        ai.Usage{InputTokens: 1, OutputTokens: 1},
	}, nil
}

// failingTrackers is a tracker reader whose lookup always fails.
type failingTrackers struct{}

func (failingTrackers) AIContext(context.Context, string) (string, error) {
	return "", context.DeadlineExceeded
}

func TestInsightReadsTrackersOnlyWhenAllowed(t *testing.T) {
	router, db := newAPI(t, testConfig())
	user := newTestUser(t, router)
	token := user.AccessToken

	first := mustCreateJournal(t, router, token, map[string]any{
		"content": "I could not sleep well because of work.", "entry_date": "2026-11-10",
	})
	second := mustCreateJournal(t, router, token, map[string]any{
		"content": "I want to protect my evenings from work.", "entry_date": "2026-11-12",
	})
	const marker = "INSIGHT_TRACKER_MARKER"
	trackerCall(t, router, http.MethodPost, "/trackers", token, map[string]any{
		"id": uuid.NewString(), "kind": "alcohol", "name": marker, "goal": "quit", "started_at": daysAgo(8),
	}, http.StatusCreated)

	privacyService := privacy.NewService(privacy.NewRepository(db.Gorm), testLogger())
	trackerService := tracker.NewService(tracker.NewRepository(db.Gorm), testLogger()).WithContextGate(privacyService)
	llm := &insightCaptureLLM{reply: insightReply([]string{first.ID, second.ID}, 0.72)}
	generate := func(reader insight.TrackerReader) *insight.GenerationService {
		return insight.NewGenerationService(insight.NewRepository(db.Gorm), llm, "fake-chat", "fake", nil, testLogger()).
			WithPrivacy(privacyService).WithTrackers(reader)
	}
	// Each request needs its own period, or the second would be a repeat.
	day := 0
	ask := func(reader insight.TrackerReader) (system string, outcome string) {
		t.Helper()
		day++
		accepted := postInsightAPI(t, router, token, uuid.NewString(), map[string]any{
			"period": "custom", "start_date": "2026-11-01", "end_date": fmt.Sprintf("2026-11-%02d", 14+day),
		})
		if accepted.Status != http.StatusAccepted {
			t.Fatalf("request insight = %d: %s", accepted.Status, accepted.Body)
		}
		jobID := decodeJSON[insightAcceptedEnvelope](t, accepted.Body).Data.JobID
		before := llm.calls
		processAllJobs(t, newInsightWorker(db, generate(reader)))
		view := decodeJSON[insightJobEnvelope](t, do(t, router, http.MethodGet,
			"/api/v1/insight-jobs/"+jobID, requestOptions{token: token}).Body).Data
		if view.Outcome == nil {
			t.Fatalf("job has no outcome: %+v", view)
		}
		if llm.calls == before {
			return "", *view.Outcome
		}
		return llm.system, *view.Outcome
	}
	setPrivacy := func(body map[string]any) {
		t.Helper()
		trackerCall(t, router, http.MethodPut, "/me/privacy", token, body, http.StatusOK)
	}

	// Off until the user turns it on.
	system, outcome := ask(trackerService)
	if outcome != "insight_created" || strings.Contains(system, marker) {
		t.Fatalf("an insight read a tracker the user never shared (outcome %s)", outcome)
	}
	if !strings.Contains(system, "has not shared habit trackers") {
		t.Fatal("the prompt does not say that no tracker was shared")
	}

	setPrivacy(map[string]any{"tracker_context_enabled": true})
	system, outcome = ask(trackerService)
	if outcome != "insight_created" {
		t.Fatalf("outcome = %s", outcome)
	}
	if !strings.Contains(system, marker) || !strings.Contains(system, "<habit_trackers>") {
		t.Fatalf("an insight did not read an allowed tracker:\n%s", system)
	}
	if strings.Contains(system, "note:") {
		t.Fatal("a note reached the prompt")
	}
	if !strings.Contains(system, "They are not evidence") {
		t.Fatal("the prompt does not say that trackers are not evidence")
	}

	// A failed lookup leaves the trackers out and still makes the insight.
	system, outcome = ask(failingTrackers{})
	if outcome != "insight_created" || strings.Contains(system, marker) {
		t.Fatalf("a failed tracker lookup was not left out (outcome %s)", outcome)
	}

	// Without any reader wired in, nothing is read.
	system, outcome = ask(nil)
	if outcome != "insight_created" || strings.Contains(system, marker) {
		t.Fatalf("an insight with no tracker reader read a tracker (outcome %s)", outcome)
	}

	// The switch off again: nothing is read.
	setPrivacy(map[string]any{"tracker_context_enabled": false})
	if system, _ := ask(trackerService); strings.Contains(system, marker) {
		t.Fatal("turning the switch off did not stop the tracker context")
	}
}

// Trackers are background, never a source: with one journal and a shared
// tracker there is still not enough to write an insight, and the model is not
// asked.
func TestInsightTrackersDoNotCountAsEvidence(t *testing.T) {
	router, db := newAPI(t, testConfig())
	token := newTestUser(t, router).AccessToken

	mustCreateJournal(t, router, token, map[string]any{
		"content": "Only one eligible entry.", "entry_date": "2026-11-10",
	})
	trackerCall(t, router, http.MethodPost, "/trackers", token, map[string]any{
		"id": uuid.NewString(), "kind": "alcohol", "goal": "quit", "started_at": daysAgo(8),
	}, http.StatusCreated)
	trackerCall(t, router, http.MethodPut, "/me/privacy", token, map[string]any{"tracker_context_enabled": true}, http.StatusOK)

	privacyService := privacy.NewService(privacy.NewRepository(db.Gorm), testLogger())
	trackerService := tracker.NewService(tracker.NewRepository(db.Gorm), testLogger()).WithContextGate(privacyService)
	llm := &insightCaptureLLM{reply: insightReply([]string{uuid.NewString(), uuid.NewString()}, 0.8)}
	generation := insight.NewGenerationService(insight.NewRepository(db.Gorm), llm, "fake-chat", "fake", nil, testLogger()).
		WithPrivacy(privacyService).WithTrackers(trackerService)

	accepted := postInsightAPI(t, router, token, uuid.NewString(), map[string]any{
		"period": "custom", "start_date": "2026-11-01", "end_date": "2026-11-15",
	})
	if accepted.Status != http.StatusAccepted {
		t.Fatalf("request insight = %d: %s", accepted.Status, accepted.Body)
	}
	jobID := decodeJSON[insightAcceptedEnvelope](t, accepted.Body).Data.JobID
	processAllJobs(t, newInsightWorker(db, generation))

	view := decodeJSON[insightJobEnvelope](t, do(t, router, http.MethodGet,
		"/api/v1/insight-jobs/"+jobID, requestOptions{token: token}).Body).Data
	if view.Outcome == nil || *view.Outcome != "insufficient_evidence" {
		t.Fatalf("job = %+v, want insufficient_evidence", view)
	}
	if llm.calls != 0 {
		t.Fatalf("the model was called %d times with one source and a tracker", llm.calls)
	}
}

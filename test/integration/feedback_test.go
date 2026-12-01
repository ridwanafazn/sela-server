//go:build integration

package integration_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
)

type messageFeedbackPayload struct {
	ID            string `json:"id"`
	MessageID     string `json:"message_id"`
	Helpful       bool   `json:"helpful"`
	SourceCorrect *bool  `json:"source_correct"`
}

type messageFeedbackEnvelope struct {
	Data  messageFeedbackPayload `json:"data"`
	Error errorPayload           `json:"error"`
}

func TestCompanionFeedbackFlow(t *testing.T) {
	router, db := newAPI(t, testConfig())
	user := newTestUser(t, router)

	journal := mustCreateJournal(t, router, user.AccessToken, map[string]any{
		"title":      "Jalan pagi",
		"content":    "Aku berjalan pagi dan pikiranku terasa lebih tenang.",
		"entry_date": "2026-01-19",
	})
	_ = journal
	conversation := mustCreateConversation(t, router, user.AccessToken, "Feedback")
	sent := sendMessageAPI(t, router, user.AccessToken, conversation.ID, uuid.NewString(), "jalan pagi")
	if sent.Status != http.StatusOK {
		t.Fatalf("send message = %d: %s", sent.Status, sent.Body)
	}
	payload := decodeJSON[sendEnvelope](t, sent.Body).Data
	if len(payload.AssistantMessage.Sources) == 0 {
		t.Fatal("expected a sourced assistant message")
	}

	helpful := true
	sourceCorrect := true
	first := do(t, router, http.MethodPost, "/api/v1/messages/"+payload.AssistantMessage.ID+"/feedback", requestOptions{
		token: user.AccessToken,
		body: map[string]any{
			"helpful":        helpful,
			"source_correct": sourceCorrect,
		},
	})
	if first.Status != http.StatusOK {
		t.Fatalf("submit feedback = %d: %s", first.Status, first.Body)
	}
	feedback := decodeJSON[messageFeedbackEnvelope](t, first.Body).Data
	if feedback.MessageID != payload.AssistantMessage.ID || !feedback.Helpful {
		t.Errorf("feedback = %+v", feedback)
	}
	if feedback.SourceCorrect == nil || !*feedback.SourceCorrect {
		t.Errorf("source_correct = %v, want true", feedback.SourceCorrect)
	}

	second := do(t, router, http.MethodPost, "/api/v1/messages/"+payload.AssistantMessage.ID+"/feedback", requestOptions{
		token: user.AccessToken,
		body: map[string]any{
			"helpful":        false,
			"source_correct": false,
		},
	})
	if second.Status != http.StatusOK {
		t.Fatalf("second feedback = %d: %s", second.Status, second.Body)
	}

	var count int
	if err := db.SQL.QueryRowContext(t.Context(),
		`SELECT count(*) FROM message_feedback WHERE message_id = $1`,
		payload.AssistantMessage.ID,
	).Scan(&count); err != nil {
		t.Fatalf("count feedback: %v", err)
	}
	if count != 2 {
		t.Errorf("feedback rows = %d, want 2 append-only rows", count)
	}

	missingHelpful := do(t, router, http.MethodPost, "/api/v1/messages/"+payload.AssistantMessage.ID+"/feedback", requestOptions{
		token: user.AccessToken,
		body:  map[string]any{"source_correct": true},
	})
	if missingHelpful.Status != http.StatusBadRequest {
		t.Errorf("missing helpful = %d, want 400: %s", missingHelpful.Status, missingHelpful.Body)
	}

	// User messages cannot be used as feedback targets.
	invalidTarget := do(t, router, http.MethodPost, "/api/v1/messages/"+payload.UserMessage.ID+"/feedback", requestOptions{
		token: user.AccessToken,
		body:  map[string]any{"helpful": true},
	})
	if invalidTarget.Status != http.StatusNotFound {
		t.Errorf("user message feedback = %d, want 404", invalidTarget.Status)
	}

	// Source correctness is not meaningful when the answer has no sources.
	plainConversation := mustCreateConversation(t, router, user.AccessToken, "No sources")
	plain := sendMessageAPI(t, router, user.AccessToken, plainConversation.ID, uuid.NewString(), "hello")
	if plain.Status != http.StatusOK {
		t.Fatalf("plain message = %d: %s", plain.Status, plain.Body)
	}
	plainPayload := decodeJSON[sendEnvelope](t, plain.Body).Data
	if len(plainPayload.AssistantMessage.Sources) != 0 {
		t.Fatal("expected a message without sources")
	}
	invalidSource := do(t, router, http.MethodPost, "/api/v1/messages/"+plainPayload.AssistantMessage.ID+"/feedback", requestOptions{
		token: user.AccessToken,
		body: map[string]any{
			"helpful":        true,
			"source_correct": true,
		},
	})
	if invalidSource.Status != http.StatusBadRequest {
		t.Errorf("source_correct without sources = %d, want 400: %s", invalidSource.Status, invalidSource.Body)
	}

	// Another user cannot submit feedback for this message.
	stranger := newTestUser(t, router)
	forbidden := do(t, router, http.MethodPost, "/api/v1/messages/"+payload.AssistantMessage.ID+"/feedback", requestOptions{
		token: stranger.AccessToken,
		body:  map[string]any{"helpful": true},
	})
	if forbidden.Status != http.StatusNotFound {
		t.Errorf("stranger feedback = %d, want 404", forbidden.Status)
	}
}

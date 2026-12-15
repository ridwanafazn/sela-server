//go:build integration

package integration_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestUnnamedChatsAreNamedAndTypedNamesKept(t *testing.T) {
	router, _ := newAPI(t, testConfig())
	user := newTestUser(t, router)
	stranger := newTestUser(t, router)

	name := func(id, token string) apiResult {
		return do(t, router, http.MethodPost, "/api/v1/conversations/"+id+"/title", requestOptions{token: token})
	}
	title := func(result apiResult) string {
		t.Helper()
		if result.Status != http.StatusOK {
			t.Fatalf("name = %d: %s", result.Status, result.Body)
		}
		got := decodeJSON[conversationEnvelope](t, result.Body).Data.Title
		if got == nil {
			return ""
		}
		return *got
	}

	created := createConversationAPI(t, router, user.AccessToken, map[string]any{})
	if created.Status != http.StatusCreated {
		t.Fatalf("create = %d: %s", created.Status, created.Body)
	}
	chat := decodeJSON[conversationEnvelope](t, created.Body).Data
	// Nothing to name yet.
	if got := title(name(chat.ID, user.AccessToken)); got != "" {
		t.Fatalf("named an empty chat %q", got)
	}
	if sent := sendMessageAPI(t, router, user.AccessToken, chat.ID, uuid.NewString(), "aku susah tidur karena revisi"); sent.Status != http.StatusOK {
		t.Fatalf("send = %d: %s", sent.Status, sent.Body)
	}
	got := title(name(chat.ID, user.AccessToken))
	words := len(strings.Fields(got))
	if words < 2 || words > 4 || got != strings.ToLower(got) {
		t.Fatalf("title = %q", got)
	}
	if again := title(name(chat.ID, user.AccessToken)); again != got {
		t.Fatalf("renamed %q to %q", got, again)
	}
	if name(chat.ID, stranger.AccessToken).Status != http.StatusNotFound {
		t.Fatal("a stranger could name the chat")
	}

	typed := mustCreateConversation(t, router, user.AccessToken, "Punyaku Sendiri")
	sendMessageAPI(t, router, user.AccessToken, typed.ID, uuid.NewString(), "halo")
	if kept := title(name(typed.ID, user.AccessToken)); kept != "Punyaku Sendiri" {
		t.Fatalf("typed name became %q", kept)
	}
}

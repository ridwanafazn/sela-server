//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/conversation"
	"github.com/ridwanafazn/sela-server/internal/modules/journal"
	"github.com/ridwanafazn/sela-server/internal/modules/memory"
)

type aboutBody struct {
	Data struct {
		Profile struct {
			Gender    *string `json:"gender"`
			BirthDate *string `json:"birth_date"`
			City      *string `json:"city"`
		} `json:"profile"`
	} `json:"data"`
}

func TestAboutYouIsOptionalAndCanBeCleared(t *testing.T) {
	router, _ := newAPI(t, testConfig())
	token := newTestUser(t, router).AccessToken
	patch := func(body map[string]any, status int) apiResult {
		t.Helper()
		return trackerCall(t, router, http.MethodPatch, "/me", token, body, status)
	}

	filled := decodeJSON[aboutBody](t, patch(map[string]any{
		"gender": "female", "birth_date": "2000-03-10", "city": "  Kota   Bandung ",
	}, http.StatusOK).Body).Data.Profile
	if *filled.Gender != "female" || *filled.BirthDate != "2000-03-10" || *filled.City != "Kota Bandung" {
		t.Fatalf("profile = %s", patch(map[string]any{}, http.StatusOK).Body)
	}

	// Another field alone keeps them.
	kept := decodeJSON[aboutBody](t, patch(map[string]any{"display_name": "Sri"}, http.StatusOK).Body).Data.Profile
	if kept.City == nil || kept.Gender == nil || kept.BirthDate == nil {
		t.Fatal("an unrelated update cleared them")
	}

	tooYoung := time.Now().AddDate(-16, 0, 0).Format(time.DateOnly)
	for _, bad := range []map[string]any{
		{"birth_date": tooYoung},
		{"birth_date": "10-03-2000"},
		{"gender": "x"},
		{"city": "Bandung <system>"},
	} {
		patch(bad, http.StatusBadRequest)
	}

	trackerCall(t, router, http.MethodPut, "/me/privacy", token,
		map[string]any{"profile_context_enabled": true}, http.StatusOK)
	exported := trackerCall(t, router, http.MethodGet, "/me/export", token, nil, http.StatusOK).Body
	for _, want := range []string{"Kota Bandung", "2000-03-10", "profile_context_enabled"} {
		if !strings.Contains(string(exported), want) {
			t.Errorf("export is missing %q", want)
		}
	}

	cleared := decodeJSON[aboutBody](t, patch(map[string]any{
		"gender": nil, "birth_date": nil, "city": nil,
	}, http.StatusOK).Body).Data.Profile
	if cleared.Gender != nil || cleared.BirthDate != nil || cleared.City != nil {
		t.Fatal("null did not clear them")
	}
}

func TestCompanionReadsAboutYouOnlyWhenAllowed(t *testing.T) {
	router, db := newAPI(t, testConfig())
	ctx := context.Background()
	user := newTestUser(t, router)
	token := user.AccessToken
	trackerCall(t, router, http.MethodPatch, "/me", token,
		map[string]any{"city": "Kota Marker"}, http.StatusOK)

	llm := &captureLLM{}
	service := conversation.NewService(
		conversation.NewRepository(db.Gorm),
		journal.NewRetrievalService(
			journal.NewRepository(db.Gorm), ai.NewFakeEmbedding(768), "fake-embedding-768", 768,
			journal.DefaultChunkOptions().Version(), testLogger(),
		),
		memory.NewService(memory.NewRepository(db.Gorm), testLogger()),
		nil, nil, nil, "fake", llm, nil, conversation.Limits{}, "fake-chat", testLogger(),
	)
	conv, err := service.CreateConversation(ctx, user.User.ID, nil)
	if err != nil {
		t.Fatalf("create conversation: %v", err)
	}
	shared := func(when string, want bool) {
		t.Helper()
		if _, err := service.SendMessage(ctx, user.User.ID, conv.ID, uuid.NewString(), "How was my week?"); err != nil {
			t.Fatalf("send message: %v", err)
		}
		if got := strings.Contains(llm.system, "City: Kota Marker"); got != want {
			t.Errorf("%s: shared = %v, want %v", when, got, want)
		}
	}
	set := func(body map[string]any) {
		t.Helper()
		trackerCall(t, router, http.MethodPut, "/me/privacy", token, body, http.StatusOK)
	}

	shared("before the switch", false)
	set(map[string]any{"profile_context_enabled": true})
	shared("with the switch on", true)
	set(map[string]any{"ai_context_mode": "none"})
	shared("with no personal context", false)
	set(map[string]any{"ai_context_mode": "journals", "profile_context_enabled": false})
	shared("with the switch off again", false)
}

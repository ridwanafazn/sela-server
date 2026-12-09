//go:build integration

package integration_test

import (
	"context"
	"log/slog"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/ridwanafazn/sela-server/internal/modules/privacy"
	"github.com/ridwanafazn/sela-server/internal/platform/consent"
)

func TestAIFeaturesWaitForConsent(t *testing.T) {
	cfg := testConfig()
	cfg.PrePublic.RequireConsentForAI = true
	router, _ := newAPI(t, cfg)
	user := newTestUser(t, router)
	conversation := mustCreateConversation(t, router, user.AccessToken, "uji")

	refused := func(name string, result apiResult) {
		t.Helper()
		if result.Status != http.StatusForbidden {
			t.Fatalf("%s before consent = %d, want 403: %s", name, result.Status, result.Body)
		}
		if got := decodeJSON[sendEnvelope](t, result.Body).Error.Code; got != "CONSENT_REQUIRED" {
			t.Errorf("%s error code = %q, want CONSENT_REQUIRED", name, got)
		}
	}

	refused("companion message", sendMessageAPI(t, router, user.AccessToken, conversation.ID, uuid.NewString(), "Halo"))
	refused("insight", do(t, router, http.MethodPost, "/api/v1/insights", requestOptions{
		token: user.AccessToken,
		body:  map[string]any{"period": "week"},
	}))

	// Writing and reading a journal never needs consent.
	if result := do(t, router, http.MethodGet, "/api/v1/journals", requestOptions{token: user.AccessToken}); result.Status != http.StatusOK {
		t.Fatalf("list journals without consent = %d, want 200", result.Status)
	}

	// An old terms version is refused, and does not unlock anything.
	stale := do(t, router, http.MethodPut, "/api/v1/me/consents", requestOptions{
		token: user.AccessToken,
		body:  map[string]any{"adult_confirmed": true, "terms_version": "2020-01-01", "privacy_version": "2026-11-21"},
	})
	if stale.Status != http.StatusBadRequest {
		t.Fatalf("stale terms = %d, want 400: %s", stale.Status, stale.Body)
	}
	refused("companion message after a refused consent", sendMessageAPI(t, router, user.AccessToken, conversation.ID, uuid.NewString(), "Halo"))

	accepted := do(t, router, http.MethodPut, "/api/v1/me/consents", requestOptions{
		token: user.AccessToken,
		body:  map[string]any{"adult_confirmed": true, "terms_version": "2026-11-21", "privacy_version": "2026-11-21"},
	})
	if accepted.Status != http.StatusOK {
		t.Fatalf("accept consent = %d: %s", accepted.Status, accepted.Body)
	}
	if result := sendMessageAPI(t, router, user.AccessToken, conversation.ID, uuid.NewString(), "Halo"); result.Status != http.StatusCreated && result.Status != http.StatusOK {
		t.Fatalf("companion message after consent = %d: %s", result.Status, result.Body)
	}
}

func TestAIFeaturesOpenWhenConsentIsNotRequired(t *testing.T) {
	router, _ := newAPI(t, testConfig())
	user := newTestUser(t, router)
	conversation := mustCreateConversation(t, router, user.AccessToken, "uji")

	if result := sendMessageAPI(t, router, user.AccessToken, conversation.ID, uuid.NewString(), "Halo"); result.Status != http.StatusCreated && result.Status != http.StatusOK {
		t.Fatalf("companion message with the gate off = %d: %s", result.Status, result.Body)
	}
}

// Memory and theme extraction run in the background, so they cannot answer with
// an error; they must simply not run until the account consented.
func TestBackgroundExtractionWaitsForConsent(t *testing.T) {
	cfg := testConfig()
	cfg.PrePublic.RequireConsentForAI = true
	router, db := newAPI(t, cfg)
	user := newTestUser(t, router)
	ctx := context.Background()

	lookup := consent.ForConfig(db.Gorm, true, cfg.PrePublic.TermsVersion, cfg.PrePublic.PrivacyVersion)
	service := privacy.NewService(privacy.NewRepository(db.Gorm), slog.Default()).WithConsent(lookup)

	memory, err := service.MemoryExtractionEnabled(ctx, user.User.ID)
	if err != nil || memory {
		t.Fatalf("memory extraction before consent = %v, %v; want false, nil", memory, err)
	}

	accepted := do(t, router, http.MethodPut, "/api/v1/me/consents", requestOptions{
		token: user.AccessToken,
		body:  map[string]any{"adult_confirmed": true, "terms_version": "2026-11-21", "privacy_version": "2026-11-21"},
	})
	if accepted.Status != http.StatusOK {
		t.Fatalf("accept consent = %d: %s", accepted.Status, accepted.Body)
	}
	memory, err = service.MemoryExtractionEnabled(ctx, user.User.ID)
	if err != nil || !memory {
		t.Fatalf("memory extraction after consent = %v, %v; want true, nil", memory, err)
	}
}

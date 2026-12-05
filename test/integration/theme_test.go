//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/privacy"
	"github.com/ridwanafazn/sela-server/internal/modules/theme"
	"github.com/ridwanafazn/sela-server/internal/platform/database"
)

type themeLLM struct {
	reply string
	calls int
}

func (l *themeLLM) Generate(context.Context, ai.GenerateRequest) (*ai.GenerateResponse, error) {
	l.calls++
	return &ai.GenerateResponse{Content: l.reply, Model: "fake-chat", FinishReason: "stop"}, nil
}

type themeOverview struct {
	Data struct {
		JournalCount int `json:"journal_count"`
		Themes       []struct {
			ID         string `json:"id"`
			Name       string `json:"name"`
			EntryCount int    `json:"entry_count"`
		} `json:"themes"`
	} `json:"data"`
}

type journalThemes struct {
	Data []theme.JournalTheme `json:"data"`
}

// themeCall performs a request and checks the response against the contract.
func themeCall(t *testing.T, router *gin.Engine, method, path, token string, body any, want int) apiResult {
	t.Helper()
	result := do(t, router, method, "/api/v1"+path, requestOptions{body: body, token: token, ip: "203.0.113.210"})
	if result.Status != want {
		t.Fatalf("%s %s = %d, want %d: %s", method, path, result.Status, want, result.Body)
	}
	request := httptest.NewRequest(method, "/api/v1"+path, nil)
	recorder := httptest.NewRecorder()
	for key, values := range result.Header {
		recorder.Header()[key] = values
	}
	recorder.WriteHeader(result.Status)
	_, _ = recorder.Write(result.Body)
	validateResponseContract(t, request, recorder)
	return result
}

func names(t *testing.T, router *gin.Engine, token, journalID string) []string {
	t.Helper()
	result := themeCall(t, router, http.MethodGet, "/journals/"+journalID+"/themes", token, nil, http.StatusOK)
	var out []string
	for _, item := range decodeJSON[journalThemes](t, result.Body).Data {
		out = append(out, item.Name)
	}
	slices.Sort(out)
	return out
}

func themeID(t *testing.T, router *gin.Engine, token, name string) string {
	t.Helper()
	result := themeCall(t, router, http.MethodGet, "/themes", token, nil, http.StatusOK)
	for _, item := range decodeJSON[themeOverview](t, result.Body).Data.Themes {
		if item.Name == name {
			return item.ID
		}
	}
	t.Fatalf("theme %q not found: %s", name, result.Body)
	return ""
}

func newExtraction(db *database.DB, llm *themeLLM) *theme.ExtractionService {
	return theme.NewExtractionService(
		theme.NewRepository(db.Gorm), llm, "fake-chat", "fake", nil,
		privacy.NewService(privacy.NewRepository(db.Gorm), testLogger()), testLogger(),
	)
}

func countJobs(t *testing.T, db *database.DB, userID, jobType string) int {
	t.Helper()
	var count int
	if err := db.SQL.QueryRow(
		`SELECT count(*) FROM scheduled_jobs WHERE user_id = $1 AND job_type = $2`, userID, jobType,
	).Scan(&count); err != nil {
		t.Fatalf("count theme jobs: %v", err)
	}
	return count
}

func TestThemesStayAsTheUserLeftThem(t *testing.T) {
	router, db := newAPI(t, testConfig())
	ctx := context.Background()
	user := newTestUser(t, router)
	token := user.AccessToken

	entry := mustCreateJournal(t, router, token, map[string]any{
		"content": "Synthetic entry about client revisions and poor sleep.", "entry_date": "2026-11-17",
	})
	llm := &themeLLM{reply: `{"themes":[{"name":"Revisi klien","sensitive":false},{"name":"Susah tidur","sensitive":false}]}`}
	extraction := newExtraction(db, llm)
	run := func(journalID string) {
		t.Helper()
		if err := extraction.ProcessJournal(ctx, journalID); err != nil {
			t.Fatalf("extract themes: %v", err)
		}
	}

	// Off by default: nothing is read.
	run(entry.ID)
	if llm.calls != 0 || len(names(t, router, token, entry.ID)) != 0 {
		t.Fatalf("themes were read before the user allowed it")
	}

	// Turning it on queues one job for the entries written before.
	themeCall(t, router, http.MethodPut, "/me/privacy", token, map[string]any{"theme_extraction_enabled": true}, http.StatusOK)
	if got := countJobs(t, db, user.User.ID, "theme.backfill"); got != 1 {
		t.Fatalf("backfill jobs after allowing = %d, want 1", got)
	}
	if err := extraction.ProcessBacklog(ctx, user.User.ID); err != nil {
		t.Fatalf("read the backlog: %v", err)
	}
	if got := names(t, router, token, entry.ID); !slices.Equal(got, []string{"Revisi klien", "Susah tidur"}) {
		t.Fatalf("themes = %v", got)
	}

	// A removed theme stays removed when the entry is read again.
	sleep := themeID(t, router, token, "Susah tidur")
	themeCall(t, router, http.MethodDelete, "/journals/"+entry.ID+"/themes/"+sleep, token, nil, http.StatusNoContent)
	run(entry.ID)
	if got := names(t, router, token, entry.ID); !slices.Equal(got, []string{"Revisi klien"}) {
		t.Fatalf("themes after removal and re-read = %v", got)
	}

	// A user theme survives re-reading, and the old name follows a rename.
	themeCall(t, router, http.MethodPost, "/journals/"+entry.ID+"/themes", token, map[string]any{"name": "Rumah"}, http.StatusCreated)
	client := themeID(t, router, token, "Revisi klien")
	themeCall(t, router, http.MethodPatch, "/themes/"+client, token, map[string]any{"name": "Kerjaan"}, http.StatusOK)
	themeCall(t, router, http.MethodPatch, "/themes/"+client, token, map[string]any{"name": "rumah"}, http.StatusConflict)
	run(entry.ID)
	if got := names(t, router, token, entry.ID); !slices.Equal(got, []string{"Kerjaan", "Rumah"}) {
		t.Fatalf("themes after rename and re-read = %v", got)
	}

	// Merge keeps one theme and sends both old names to it.
	home := themeID(t, router, token, "Rumah")
	themeCall(t, router, http.MethodPost, "/themes/"+home+"/merge", token, map[string]any{"into_theme_id": client}, http.StatusOK)
	if got := names(t, router, token, entry.ID); !slices.Equal(got, []string{"Kerjaan"}) {
		t.Fatalf("themes after merge = %v", got)
	}
	llm.reply = `{"themes":[{"name":"Rumah","sensitive":false}]}`
	run(entry.ID)
	if got := names(t, router, token, entry.ID); !slices.Equal(got, []string{"Kerjaan"}) {
		t.Fatalf("themes after reading a merged name = %v", got)
	}

	detail := themeCall(t, router, http.MethodGet, "/themes/"+client, token, nil, http.StatusOK)
	if !strings.Contains(string(detail.Body), entry.ID) {
		t.Fatalf("theme detail is missing the entry: %s", detail.Body)
	}
	export := themeCall(t, router, http.MethodGet, "/me/export", token, nil, http.StatusOK)
	if !strings.Contains(string(export.Body), `"journal_themes"`) || !strings.Contains(string(export.Body), "Kerjaan") {
		t.Fatalf("export is missing themes")
	}

	// Another account sees none of it.
	other := newTestUser(t, router).AccessToken
	themeCall(t, router, http.MethodGet, "/themes/"+client, other, nil, http.StatusNotFound)
	themeCall(t, router, http.MethodGet, "/journals/"+entry.ID+"/themes", other, nil, http.StatusNotFound)
	themeCall(t, router, http.MethodPost, "/journals/"+entry.ID+"/themes", other, map[string]any{"name": "Titipan"}, http.StatusNotFound)
	themeCall(t, router, http.MethodDelete, "/themes/"+client, other, nil, http.StatusNotFound)

	// A deleted theme is not brought back, under its name or an old one.
	themeCall(t, router, http.MethodDelete, "/themes/"+client, token, nil, http.StatusNoContent)
	for _, name := range []string{"Kerjaan", "Revisi klien", "Rumah"} {
		llm.reply = `{"themes":[{"name":"` + name + `","sensitive":false}]}`
		run(entry.ID)
		if got := names(t, router, token, entry.ID); len(got) != 0 {
			t.Fatalf("deleted theme returned as %v for %q", got, name)
		}
	}
}

func TestSensitiveThemesNeedConsent(t *testing.T) {
	router, db := newAPI(t, testConfig())
	ctx := context.Background()
	user := newTestUser(t, router)
	token := user.AccessToken
	themeCall(t, router, http.MethodPut, "/me/privacy", token, map[string]any{"theme_extraction_enabled": true}, http.StatusOK)

	entry := mustCreateJournal(t, router, token, map[string]any{
		"content": "Synthetic entry for a private subject.", "entry_date": "2026-11-18",
	})
	extraction := newExtraction(db, &themeLLM{reply: `{"themes":[{"name":"Subjek pribadi","sensitive":true}]}`})
	if err := extraction.ProcessJournal(ctx, entry.ID); err != nil {
		t.Fatalf("extract themes: %v", err)
	}
	if got := names(t, router, token, entry.ID); len(got) != 0 {
		t.Fatalf("sensitive theme stored without consent: %v", got)
	}

	overview := func() int {
		result := themeCall(t, router, http.MethodGet, "/themes?from=2026-11-01&to=2026-11-30", token, nil, http.StatusOK)
		body := decodeJSON[themeOverview](t, result.Body).Data
		if body.JournalCount != 1 {
			t.Fatalf("journal count = %d, want 1", body.JournalCount)
		}
		return len(body.Themes)
	}

	themeCall(t, router, http.MethodPut, "/memory-consent", token, map[string]any{"granted": true}, http.StatusOK)
	if err := extraction.ProcessJournal(ctx, entry.ID); err != nil {
		t.Fatalf("extract themes: %v", err)
	}
	if got := overview(); got != 1 {
		t.Fatalf("themes with consent = %d, want 1", got)
	}
	themeCall(t, router, http.MethodPut, "/memory-consent", token, map[string]any{"granted": false}, http.StatusOK)
	if got := overview(); got != 0 {
		t.Fatalf("themes after revoking = %d, want 0", got)
	}
}

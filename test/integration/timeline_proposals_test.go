//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/privacy"
	"github.com/ridwanafazn/sela-server/internal/modules/timeline"
)

// proposalModel names the first item it is shown.
type proposalModel struct {
	calls int
	seen  string
	title string
}

func (m *proposalModel) Generate(_ context.Context, request ai.GenerateRequest) (*ai.GenerateResponse, error) {
	m.calls++
	m.seen = request.Messages[0].Content
	id := regexp.MustCompile(`<item id="([^"]+)"`).FindStringSubmatch(m.seen)
	title := m.title
	if title == "" {
		title = "Lulus kuliah"
	}
	content := `{"proposals":[]}`
	if id != nil {
		content = `{"proposals":[{"source_id":"` + id[1] + `","year":2025,"title":"` + title + `","stage":""},
			{"source_id":"made-up","year":2025,"title":"Dikarang","stage":""}]}`
	}
	return &ai.GenerateResponse{Content: content, Model: "stub"}, nil
}

func TestTimelineFillsItselfAndObeysSources(t *testing.T) {
	router, db := newAPI(t, testConfig())
	user := newTestUser(t, router)
	ctx := context.Background()

	send := func(method, path, token string, body any, want int) []byte {
		t.Helper()
		result := do(t, router, method, "/api/v1"+path, requestOptions{token: token, body: body})
		if result.Status != want {
			t.Fatalf("%s %s = %d, want %d: %s", method, path, result.Status, want, result.Body)
		}
		return result.Body
	}
	written := do(t, router, http.MethodPost, "/api/v1/journals", requestOptions{
		token:   user.AccessToken,
		headers: map[string]string{"Idempotency-Key": uuid.NewString()},
		body:    map[string]any{"content": "Hari ini aku resmi lulus kuliah."},
	})
	if written.Status != http.StatusCreated {
		t.Fatalf("journal = %d: %s", written.Status, written.Body)
	}

	var userID string
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT user_id FROM journals ORDER BY created_at DESC LIMIT 1`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	model := &proposalModel{}
	proposer := timeline.NewProposer(db.Gorm, model, "stub", "stub",
		privacy.NewService(privacy.NewRepository(db.Gorm), nil), nil, nil, nil)

	// Before the person chooses anything: writing and chats on, habits off.
	start := decodeJSON[struct{ Data timeline.Overview }](t,
		send(http.MethodGet, "/life-moment-sources", user.AccessToken, nil, http.StatusOK)).Data
	if !start.Sources.Journals.On || !start.Sources.Chats.On || start.Sources.Habits.On {
		t.Fatalf("default sources = %+v", start.Sources)
	}
	const kept = "Jalan pagi sebelum membuka laptop."
	step := decodeJSON[stepEnvelope](t, send(http.MethodPost, "/steps", user.AccessToken,
		map[string]any{"text": kept}, http.StatusCreated)).Data
	send(http.MethodPatch, "/steps/"+step.ID, user.AccessToken,
		map[string]any{"status": "done"}, http.StatusOK)

	// Every source switched off reads nothing and does not ask.
	off := decodeJSON[struct{ Data timeline.Overview }](t,
		send(http.MethodPut, "/life-moment-sources", user.AccessToken,
			map[string]any{"journals": false, "chats": false, "habits": false}, http.StatusOK)).Data
	if off.Sources.Journals.On {
		t.Fatalf("sources = %+v", off.Sources)
	}
	if _, err := proposer.Refresh(ctx, userID); err != nil || model.calls != 0 {
		t.Fatalf("calls = %d, err = %v", model.calls, err)
	}
	send(http.MethodPut, "/life-moment-sources", user.AccessToken,
		map[string]any{"journals": true, "chats": false, "habits": false}, http.StatusOK)

	overview, err := proposer.Refresh(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if overview.Added != 1 || !strings.Contains(model.seen, "lulus kuliah") {
		t.Fatalf("overview = %+v", overview)
	}
	// Habits is off, so a finished step was not read.
	if strings.Contains(model.seen, kept) {
		t.Fatalf("read a step with habits off: %s", model.seen)
	}
	// Once a week. The route answers too.
	send(http.MethodPost, "/life-moments/refresh", user.AccessToken, nil, http.StatusOK)
	if _, err := proposer.Refresh(ctx, userID); err != nil || model.calls != 1 {
		t.Fatalf("calls = %d, err = %v", model.calls, err)
	}

	// Switched on, the finished step is read at the next run, once the privacy
	// settings allow tracker context too.
	if start.Sources.Habits.Allowed {
		t.Fatal("habits allowed before the privacy setting")
	}
	send(http.MethodPut, "/me/privacy", user.AccessToken,
		map[string]any{"tracker_context_enabled": true}, http.StatusOK)
	send(http.MethodPut, "/life-moment-sources", user.AccessToken,
		map[string]any{"journals": false, "chats": false, "habits": true}, http.StatusOK)
	if _, err := db.SQL.ExecContext(ctx,
		`UPDATE life_moment_fill_settings SET last_run_at = NULL WHERE user_id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := proposer.Refresh(ctx, userID); err != nil || !strings.Contains(model.seen, kept) ||
		strings.Contains(model.seen, "lulus kuliah.") {
		t.Fatalf("habits only read: %s (%v)", model.seen, err)
	}

	list := func() []momentPayload {
		t.Helper()
		return decodeJSON[struct{ Data []momentPayload }](t,
			send(http.MethodGet, "/life-moments", user.AccessToken, nil, http.StatusOK)).Data
	}
	// On the line at once, without the made-up one.
	got := list()
	if len(got) != 1 || got[0].Title != "Lulus kuliah" {
		t.Fatalf("line = %+v", got)
	}
	// The app can open the writing it came from.
	if got[0].SourceID == nil {
		t.Fatalf("no source id: %+v", got[0])
	}
	// A moment whose message was deleted for good goes with it.
	var source string
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT source_id FROM life_moments WHERE id = $1`, got[0].ID).Scan(&source); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SQL.ExecContext(ctx,
		`UPDATE life_moments SET source = 'message', source_id = $2 WHERE id = $1`, got[0].ID, uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	if left := list(); len(left) != 0 {
		t.Fatalf("orphan stayed: %+v", left)
	}
	if _, err := db.SQL.ExecContext(ctx,
		`UPDATE life_moments SET source = 'journal', source_id = $2 WHERE id = $1`, got[0].ID, source); err != nil {
		t.Fatal(err)
	}
	// Removed by the person, it is not put back by a later run, even when the
	// model words the same entry differently.
	model.title = "Wisuda sarjana"
	send(http.MethodDelete, "/life-moments/"+got[0].ID, user.AccessToken, nil, http.StatusNoContent)
	send(http.MethodPut, "/life-moment-sources", user.AccessToken,
		map[string]any{"journals": true, "chats": false, "habits": false}, http.StatusOK)
	if _, err := db.SQL.ExecContext(ctx,
		`UPDATE life_moment_fill_settings SET last_run_at = NULL WHERE user_id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	if again, err := proposer.Refresh(ctx, userID); err != nil || again.Added != 0 || len(list()) != 0 {
		t.Fatalf("came back: %+v (%v)", list(), err)
	}
	if model.calls != 3 {
		t.Fatalf("calls = %d", model.calls)
	}
}

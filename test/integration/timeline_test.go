//go:build integration

package integration_test

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

type momentPayload struct {
	ID       string  `json:"id"`
	Year     int     `json:"year"`
	Title    string  `json:"title"`
	Note     *string `json:"note"`
	Stage    *string `json:"stage"`
	SourceID *string `json:"source_id"`
}

func TestLifeMomentsAreOrderedEditedAndPrivate(t *testing.T) {
	router, _ := newAPI(t, testConfig())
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
	add := func(body map[string]any) momentPayload {
		t.Helper()
		return decodeJSON[struct{ Data momentPayload }](t,
			send(http.MethodPost, "/life-moments", user.AccessToken, body, http.StatusCreated)).Data
	}
	list := func(token string) []momentPayload {
		t.Helper()
		return decodeJSON[struct{ Data []momentPayload }](t,
			send(http.MethodGet, "/life-moments", token, nil, http.StatusOK)).Data
	}

	older := add(map[string]any{"year": 2019, "title": "  Mulai   berani bicara ", "stage": "Sekolah", "note": " "})
	if older.Title != "Mulai berani bicara" || older.Note != nil {
		t.Fatalf("cleaned = %+v", older)
	}
	add(map[string]any{"year": 2025, "title": "Lulus"})

	for _, bad := range []map[string]any{
		{"year": 1800, "title": "x"},
		{"year": time.Now().Year() + 2, "title": "x"},
		{"year": 2020, "title": "  "},
		{"year": 2020, "title": "x", "stage": strings.Repeat("a", 41)},
	} {
		send(http.MethodPost, "/life-moments", user.AccessToken, bad, http.StatusBadRequest)
	}

	if got := list(user.AccessToken); len(got) != 2 || got[0].Year != 2025 {
		t.Fatalf("order = %+v", got)
	}
	if got := list(stranger.AccessToken); len(got) != 0 {
		t.Fatalf("another person sees %+v", got)
	}

	change := map[string]any{"year": 2018, "title": "Ikut lomba"}
	send(http.MethodPut, "/life-moments/"+older.ID, stranger.AccessToken, change, http.StatusNotFound)
	send(http.MethodDelete, "/life-moments/"+older.ID, stranger.AccessToken, nil, http.StatusNotFound)
	changed := decodeJSON[struct{ Data momentPayload }](t,
		send(http.MethodPut, "/life-moments/"+older.ID, user.AccessToken, change, http.StatusOK)).Data
	if changed.Year != 2018 || changed.Title != "Ikut lomba" || changed.Stage != nil {
		t.Fatalf("changed = %+v", changed)
	}

	send(http.MethodDelete, "/life-moments/"+older.ID, user.AccessToken, nil, http.StatusNoContent)
	if got := list(user.AccessToken); len(got) != 1 {
		t.Fatalf("after delete = %+v", got)
	}
}

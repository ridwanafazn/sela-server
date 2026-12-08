//go:build integration

package integration_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type trackerBody struct {
	Data struct {
		ID         string  `json:"id"`
		Kind       string  `json:"kind"`
		Name       *string `json:"name"`
		Goal       string  `json:"goal"`
		ArchivedAt *string `json:"archived_at"`
		Summary    struct {
			CurrentRunDays *int `json:"current_run_days"`
			LongestRunDays *int `json:"longest_run_days"`
			TotalDays      int  `json:"total_days"`
			SlipCount      int  `json:"slip_count"`
			Slips60d       int  `json:"slips_60d"`
			Urges30d       int  `json:"urges_30d"`
		} `json:"summary"`
	} `json:"data"`
}

type trackerList struct {
	Data []struct {
		ID string `json:"id"`
	} `json:"data"`
}

type trackerEvents struct {
	Data []struct {
		ID   string `json:"id"`
		Kind string `json:"kind"`
	} `json:"data"`
	Pagination struct {
		NextCursor *string `json:"next_cursor"`
		HasMore    bool    `json:"has_more"`
	} `json:"pagination"`
}

func daysAgo(days int) string {
	return time.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour).Format(time.RFC3339)
}

func trackerCall(t *testing.T, router *gin.Engine, method, path, token string, body any, want int) apiResult {
	t.Helper()
	return themeCall(t, router, method, path, token, body, want)
}

func intIs(t *testing.T, name string, got *int, want int) {
	t.Helper()
	if got == nil || *got != want {
		t.Fatalf("%s = %v, want %d", name, got, want)
	}
}

func TestTrackerRunsStayWhole(t *testing.T) {
	router, _ := newAPI(t, testConfig())
	token := newTestUser(t, router).AccessToken

	// A new tracker, and a retry with the same id returns it instead of a second.
	id := uuid.NewString()
	made := trackerCall(t, router, http.MethodPost, "/trackers", token, map[string]any{
		"id": id, "kind": "smoking", "goal": "quit", "started_at": daysAgo(40),
	}, http.StatusCreated)
	if got := decodeJSON[trackerBody](t, made.Body).Data; got.ID != id || got.Summary.TotalDays != 40 {
		t.Fatalf("created tracker = %+v", got)
	}
	trackerCall(t, router, http.MethodPost, "/trackers", token, map[string]any{
		"id": id, "kind": "smoking", "goal": "quit",
	}, http.StatusOK)
	list := decodeJSON[trackerList](t, trackerCall(t, router, http.MethodGet, "/trackers", token, nil, http.StatusOK).Body)
	if len(list.Data) != 1 {
		t.Fatalf("trackers after a retry = %d, want 1", len(list.Data))
	}

	// A slip begins another run; the longest run is kept.
	slipID := uuid.NewString()
	trackerCall(t, router, http.MethodPost, "/trackers/"+id+"/events", token, map[string]any{
		"id": slipID, "kind": "slip", "occurred_at": daysAgo(10), "note": "  ngumpul sama teman ",
	}, http.StatusCreated)
	trackerCall(t, router, http.MethodPost, "/trackers/"+id+"/events", token, map[string]any{
		"id": slipID, "kind": "slip", "occurred_at": daysAgo(10),
	}, http.StatusOK)
	for i := 0; i < 3; i++ {
		trackerCall(t, router, http.MethodPost, "/trackers/"+id+"/events", token, map[string]any{
			"kind": "urge", "occurred_at": daysAgo(i + 1),
		}, http.StatusCreated)
	}
	got := decodeJSON[trackerBody](t, trackerCall(t, router, http.MethodGet, "/trackers/"+id, token, nil, http.StatusOK).Body).Data
	intIs(t, "current run", got.Summary.CurrentRunDays, 10)
	intIs(t, "longest run", got.Summary.LongestRunDays, 30)
	if got.Summary.SlipCount != 1 || got.Summary.Slips60d != 1 || got.Summary.Urges30d != 3 || got.Summary.TotalDays != 40 {
		t.Fatalf("summary = %+v", got.Summary)
	}

	// Events come newest first, in pages.
	first := decodeJSON[trackerEvents](t, trackerCall(t, router, http.MethodGet, "/trackers/"+id+"/events?limit=3", token, nil, http.StatusOK).Body)
	if len(first.Data) != 3 || !first.Pagination.HasMore || first.Pagination.NextCursor == nil {
		t.Fatalf("first page = %+v", first)
	}
	second := decodeJSON[trackerEvents](t, trackerCall(t, router, http.MethodGet,
		"/trackers/"+id+"/events?limit=3&cursor="+*first.Pagination.NextCursor, token, nil, http.StatusOK).Body)
	if len(second.Data) != 1 || second.Data[0].ID != slipID || second.Pagination.HasMore {
		t.Fatalf("second page = %+v", second)
	}
	trackerCall(t, router, http.MethodGet, "/trackers/"+id+"/events?cursor=not-a-cursor", token, nil, http.StatusBadRequest)
	trackerCall(t, router, http.MethodGet, "/trackers/"+id+"/events?limit=500", token, nil, http.StatusBadRequest)

	// Removing the slip joins the runs again.
	trackerCall(t, router, http.MethodDelete, "/trackers/"+id+"/events/"+slipID, token, nil, http.StatusNoContent)
	trackerCall(t, router, http.MethodDelete, "/trackers/"+id+"/events/"+slipID, token, nil, http.StatusNotFound)
	got = decodeJSON[trackerBody](t, trackerCall(t, router, http.MethodGet, "/trackers/"+id, token, nil, http.StatusOK).Body).Data
	intIs(t, "current run after removing the slip", got.Summary.CurrentRunDays, 40)
}

func TestTrackerReduceHasNoRunFigures(t *testing.T) {
	router, _ := newAPI(t, testConfig())
	token := newTestUser(t, router).AccessToken

	made := trackerCall(t, router, http.MethodPost, "/trackers", token, map[string]any{
		"kind": "social_media", "goal": "reduce", "started_at": daysAgo(5),
	}, http.StatusCreated)
	got := decodeJSON[trackerBody](t, made.Body).Data
	if got.Summary.CurrentRunDays != nil || got.Summary.LongestRunDays != nil {
		t.Fatalf("reduce tracker has run figures: %+v", got.Summary)
	}
	if got.Summary.TotalDays != 5 {
		t.Fatalf("total days = %d, want 5", got.Summary.TotalDays)
	}
}

func TestTrackerRejectsWhatDoesNotMakeSense(t *testing.T) {
	router, _ := newAPI(t, testConfig())
	token := newTestUser(t, router).AccessToken

	bad := []map[string]any{
		{"kind": "tea", "goal": "quit"},
		{"kind": "smoking", "goal": "forever"},
		{"kind": "other", "goal": "quit"},
		{"kind": "other", "goal": "quit", "name": "   "},
		{"kind": "smoking", "goal": "quit", "name": strings.Repeat("a", 41)},
		{"kind": "smoking", "goal": "quit", "started_at": time.Now().UTC().Add(48 * time.Hour).Format(time.RFC3339)},
		{"id": "not-a-uuid", "kind": "smoking", "goal": "quit"},
	}
	for _, body := range bad {
		trackerCall(t, router, http.MethodPost, "/trackers", token, body, http.StatusBadRequest)
	}

	made := trackerCall(t, router, http.MethodPost, "/trackers", token, map[string]any{
		"kind": "gambling", "goal": "quit", "started_at": daysAgo(10),
	}, http.StatusCreated)
	id := decodeJSON[trackerBody](t, made.Body).Data.ID
	events := "/trackers/" + id + "/events"
	trackerCall(t, router, http.MethodPost, events, token, map[string]any{"kind": "wish"}, http.StatusBadRequest)
	trackerCall(t, router, http.MethodPost, events, token, map[string]any{"kind": "slip", "occurred_at": daysAgo(20)}, http.StatusBadRequest)
	trackerCall(t, router, http.MethodPost, events, token, map[string]any{
		"kind": "urge", "occurred_at": time.Now().UTC().Add(48 * time.Hour).Format(time.RFC3339),
	}, http.StatusBadRequest)
	trackerCall(t, router, http.MethodPost, events, token, map[string]any{"kind": "note", "note": strings.Repeat("a", 501)}, http.StatusBadRequest)

	// The start cannot move past an event already logged.
	trackerCall(t, router, http.MethodPost, events, token, map[string]any{"kind": "urge", "occurred_at": daysAgo(8)}, http.StatusCreated)
	trackerCall(t, router, http.MethodPatch, "/trackers/"+id, token, map[string]any{"started_at": daysAgo(2)}, http.StatusBadRequest)
	trackerCall(t, router, http.MethodPatch, "/trackers/"+id, token, map[string]any{"started_at": daysAgo(15)}, http.StatusOK)
}

func TestTrackerEditAndArchive(t *testing.T) {
	router, _ := newAPI(t, testConfig())
	token := newTestUser(t, router).AccessToken

	made := trackerCall(t, router, http.MethodPost, "/trackers", token, map[string]any{
		"kind": "other", "name": "Kopi", "goal": "reduce",
	}, http.StatusCreated)
	id := decodeJSON[trackerBody](t, made.Body).Data.ID

	trackerCall(t, router, http.MethodPatch, "/trackers/"+id, token, map[string]any{"name": ""}, http.StatusBadRequest)
	renamed := decodeJSON[trackerBody](t, trackerCall(t, router, http.MethodPatch, "/trackers/"+id, token, map[string]any{
		"name": "  Kopi   manis ", "goal": "quit", "show_days": false,
	}, http.StatusOK).Body).Data
	if renamed.Name == nil || *renamed.Name != "Kopi manis" || renamed.Goal != "quit" {
		t.Fatalf("after edit = %+v", renamed)
	}

	trackerCall(t, router, http.MethodPatch, "/trackers/"+id, token, map[string]any{"archived": true}, http.StatusOK)
	if got := decodeJSON[trackerList](t, trackerCall(t, router, http.MethodGet, "/trackers", token, nil, http.StatusOK).Body); len(got.Data) != 0 {
		t.Fatalf("archived tracker is still listed: %+v", got)
	}
	if got := decodeJSON[trackerList](t, trackerCall(t, router, http.MethodGet, "/trackers?include_archived=true", token, nil, http.StatusOK).Body); len(got.Data) != 1 {
		t.Fatalf("include_archived = %+v", got)
	}
	trackerCall(t, router, http.MethodPatch, "/trackers/"+id, token, map[string]any{"archived": false}, http.StatusOK)
	if got := decodeJSON[trackerList](t, trackerCall(t, router, http.MethodGet, "/trackers", token, nil, http.StatusOK).Body); len(got.Data) != 1 {
		t.Fatalf("restored tracker is missing: %+v", got)
	}
}

func TestTrackerBelongsToItsOwner(t *testing.T) {
	router, db := newAPI(t, testConfig())
	owner := newTestUser(t, router)
	other := newTestUser(t, router).AccessToken

	id := uuid.NewString()
	trackerCall(t, router, http.MethodPost, "/trackers", owner.AccessToken, map[string]any{
		"id": id, "kind": "alcohol", "goal": "quit", "started_at": daysAgo(3),
	}, http.StatusCreated)
	eventID := uuid.NewString()
	trackerCall(t, router, http.MethodPost, "/trackers/"+id+"/events", owner.AccessToken, map[string]any{
		"id": eventID, "kind": "urge", "note": "malam jumat",
	}, http.StatusCreated)

	// Another user sees nothing, changes nothing, and cannot take the id.
	trackerCall(t, router, http.MethodGet, "/trackers/"+id, other, nil, http.StatusNotFound)
	trackerCall(t, router, http.MethodPatch, "/trackers/"+id, other, map[string]any{"name": "x"}, http.StatusNotFound)
	trackerCall(t, router, http.MethodDelete, "/trackers/"+id, other, nil, http.StatusNotFound)
	trackerCall(t, router, http.MethodGet, "/trackers/"+id+"/events", other, nil, http.StatusNotFound)
	trackerCall(t, router, http.MethodPost, "/trackers/"+id+"/events", other, map[string]any{"kind": "slip"}, http.StatusNotFound)
	trackerCall(t, router, http.MethodDelete, "/trackers/"+id+"/events/"+eventID, other, nil, http.StatusNotFound)
	trackerCall(t, router, http.MethodPost, "/trackers", other, map[string]any{"id": id, "kind": "smoking", "goal": "quit"}, http.StatusConflict)
	if got := decodeJSON[trackerList](t, trackerCall(t, router, http.MethodGet, "/trackers", other, nil, http.StatusOK).Body); len(got.Data) != 0 {
		t.Fatalf("another user's list = %+v", got)
	}

	// Without a token nothing is served.
	trackerCall(t, router, http.MethodGet, "/trackers", "", nil, http.StatusUnauthorized)

	// The export carries the tracker and its events.
	export := string(trackerCall(t, router, http.MethodGet, "/me/export", owner.AccessToken, nil, http.StatusOK).Body)
	for _, want := range []string{`"trackers"`, `"tracker_events"`, id, eventID, "malam jumat"} {
		if !strings.Contains(export, want) {
			t.Fatalf("export is missing %q", want)
		}
	}
	if strings.Contains(string(trackerCall(t, router, http.MethodGet, "/me/export", other, nil, http.StatusOK).Body), id) {
		t.Fatal("another user's export carries the tracker")
	}

	// Deleting a tracker takes its events with it.
	trackerCall(t, router, http.MethodDelete, "/trackers/"+id, owner.AccessToken, nil, http.StatusNoContent)
	var left int
	if err := db.SQL.QueryRow(`SELECT count(*) FROM tracker_events WHERE tracker_id = $1`, id).Scan(&left); err != nil {
		t.Fatalf("count events: %v", err)
	}
	if left != 0 {
		t.Fatalf("%d events outlived their tracker", left)
	}
}

func TestTrackerDataGoesWithTheAccount(t *testing.T) {
	router, db := newAPI(t, testConfig())
	user := newTestUser(t, router)

	id := uuid.NewString()
	trackerCall(t, router, http.MethodPost, "/trackers", user.AccessToken, map[string]any{
		"id": id, "kind": "gambling", "goal": "quit",
	}, http.StatusCreated)
	trackerCall(t, router, http.MethodPost, "/trackers/"+id+"/events", user.AccessToken, map[string]any{"kind": "urge"}, http.StatusCreated)

	// The purge job runs this statement; the foreign keys do the rest.
	if _, err := db.SQL.Exec(`DELETE FROM users WHERE id = $1`, user.User.ID); err != nil {
		t.Fatalf("purge user: %v", err)
	}
	for _, table := range []string{"trackers", "tracker_events"} {
		var left int
		if err := db.SQL.QueryRow(`SELECT count(*) FROM `+table+` WHERE user_id = $1`, user.User.ID).Scan(&left); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if left != 0 {
			t.Fatalf("%d rows left in %s after the account was purged", left, table)
		}
	}
}

func TestTrackerLimit(t *testing.T) {
	router, _ := newAPI(t, testConfig())
	token := newTestUser(t, router).AccessToken

	var last string
	for i := 0; i < 20; i++ {
		last = uuid.NewString()
		trackerCall(t, router, http.MethodPost, "/trackers", token, map[string]any{"id": last, "kind": "food", "goal": "reduce"}, http.StatusCreated)
	}
	trackerCall(t, router, http.MethodPost, "/trackers", token, map[string]any{"kind": "food", "goal": "reduce"}, http.StatusBadRequest)
	trackerCall(t, router, http.MethodPost, "/trackers", token, map[string]any{"id": uuid.NewString(), "kind": "food", "goal": "reduce"}, http.StatusBadRequest)

	// A retry of a create that was already stored still succeeds at the limit.
	trackerCall(t, router, http.MethodPost, "/trackers", token, map[string]any{"id": last, "kind": "food", "goal": "reduce"}, http.StatusOK)
}

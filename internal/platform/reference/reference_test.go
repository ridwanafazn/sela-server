package reference

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestFindMergesSourcesAndCaches(t *testing.T) {
	var mu sync.Mutex
	var calls []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls = append(calls, r.URL.Path+"?"+r.URL.RawQuery)
		mu.Unlock()
		if r.URL.Path == "/wiki" {
			_, _ = w.Write([]byte(`{"query":{"pages":{"1":{"title":"Sunk cost","fullurl":"https://en.wikipedia.org/wiki/Sunk_cost","extract":"A cost already paid."}}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"results":[{"id":"https://openalex.org/W1","title":"The sunk cost effect","publication_year":1985,
			"authorships":[{"author":{"display_name":"A One"}},{"author":{"display_name":"B Two"}}],
			"abstract_inverted_index":{"matter":[2],"Costs":[0],"still":[1]}},
			{"id":"http://unsafe.example","title":"No safe link"}]}`))
	}))
	defer server.Close()
	finder := NewWeb("")
	finder.openAlexURL, finder.wikipediaURL = server.URL+"/works", server.URL+"/wiki"

	found := finder.Find(context.Background(), "sunk cost")
	if len(found) != 2 {
		t.Fatalf("found = %+v, want the overview and one work", found)
	}
	work := found[1]
	if work.Authors != "A One & B Two" || work.Summary != "Costs still matter" || work.URL != "https://openalex.org/W1" {
		t.Errorf("work = %+v", work)
	}
	finder.Find(context.Background(), "sunk cost")
	if len(calls) != 3 {
		t.Errorf("calls = %d, want 3: the second look-up is cached", len(calls))
	}
}

func TestFindLeavesOutAFailingSourceAndAnUnrelatedOverview(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/wiki" {
			_, _ = w.Write([]byte(`{"query":{"pages":{"1":{"title":"Bank run","fullurl":"https://en.wikipedia.org/wiki/Bank_run"}}}}`))
			return
		}
		http.Error(w, "slow down", http.StatusTooManyRequests)
	}))
	defer server.Close()
	finder := NewWeb("")
	finder.openAlexURL, finder.wikipediaURL = server.URL+"/works", server.URL+"/wiki"

	if found := finder.Find(context.Background(), "demand withdraw"); len(found) != 0 {
		t.Fatalf("found = %+v, want nothing", found)
	}
	if _, kept := finder.cache["demand withdraw"]; kept {
		t.Error("a partial answer was cached")
	}
	if text := shorten(strings.Repeat("é", maxSummaryRunes+10)); len([]rune(text)) != maxSummaryRunes+1 {
		t.Errorf("summary runes = %d", len([]rune(text)))
	}
}

func TestTitlePhraseKeepsAtLeastTwoWords(t *testing.T) {
	for term, want := range map[string]string{
		"sunk cost fallacy":       "sunk cost",
		"demand-withdraw pattern": "demand-withdraw",
		"attachment theory":       "attachment theory",
		"rejection sensitivity":   "rejection sensitivity",
	} {
		if got := titlePhrase(term); got != want {
			t.Errorf("titlePhrase(%q) = %q, want %q", term, got, want)
		}
	}
}

// Package reference looks up published material about a named concept, so the
// Companion can name a theory from something it can show rather than from
// memory alone. Only the concept's name leaves the server.
package reference

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Reference is one published item about a concept.
type Reference struct {
	Title   string
	Authors string
	Year    int
	URL     string
	Summary string
}

// Finder looks up a short English concept name.
type Finder interface {
	Find(ctx context.Context, term string) []Reference
}

const (
	openAlexURL  = "https://api.openalex.org/works"
	wikipediaURL = "https://en.wikipedia.org/w/api.php"

	// Psychology, social sciences, medicine, health professions, decision
	// sciences and economics.
	openAlexFields = "primary_topic.field.id:32|33|27|36|18|20"

	searchTimeout   = 4 * time.Second
	maxBody         = 2 << 20
	maxSummaryRunes = 500
	cacheTTL        = 24 * time.Hour
	cacheMax        = 500
	recentYears     = 8
	classicResults  = 1
	recentResults   = 4
	recentFetched   = 15
)

// Titles that weigh the evidence, criticism included.
var appraisal = regexp.MustCompile(`(?i)review|meta-analy|scientific|critic`)

// Web searches OpenAlex and Wikipedia.
type Web struct {
	client       *http.Client
	apiKey       string
	openAlexURL  string
	wikipediaURL string
	now          func() time.Time

	mu    sync.Mutex
	cache map[string]cached
}

type cached struct {
	references []Reference
	expires    time.Time
}

// NewWeb creates the finder. apiKey is an optional OpenAlex key.
func NewWeb(apiKey string) *Web {
	return &Web{
		client:       &http.Client{Timeout: searchTimeout},
		apiKey:       apiKey,
		openAlexURL:  openAlexURL,
		wikipediaURL: wikipediaURL,
		now:          time.Now,
		cache:        map[string]cached{},
	}
}

// Find returns an overview, the most cited work and recent well cited works on
// term. A source that fails or is slow is left out.
func (w *Web) Find(ctx context.Context, term string) []Reference {
	w.mu.Lock()
	entry, ok := w.cache[term]
	w.mu.Unlock()
	if ok && w.now().Before(entry.expires) {
		return entry.references
	}

	ctx, cancel := context.WithTimeout(ctx, searchTimeout)
	defer cancel()

	searches := []func() ([]Reference, error){
		func() ([]Reference, error) { return w.overview(ctx, term) },
		func() ([]Reference, error) { return w.works(ctx, term, "cited_by_count:>30", classicResults) },
		// The most cited work is usually the oldest; this is where later
		// reviews and criticism show up.
		func() ([]Reference, error) {
			since := fmt.Sprintf("from_publication_date:%d-01-01", w.now().Year()-recentYears)
			works, err := w.works(ctx, term, since, recentFetched)
			sort.SliceStable(works, func(i, j int) bool {
				return appraisal.MatchString(works[i].Title) && !appraisal.MatchString(works[j].Title)
			})
			return works[:min(len(works), recentResults)], err
		},
	}
	results := make([][]Reference, len(searches))
	failed := make([]error, len(searches))
	var wait sync.WaitGroup
	for index, search := range searches {
		wait.Add(1)
		go func() {
			defer wait.Done()
			results[index], failed[index] = search()
		}()
	}
	wait.Wait()

	var found []Reference
	seen := map[string]bool{}
	complete := true
	for index, group := range results {
		complete = complete && failed[index] == nil
		for _, item := range group {
			key := strings.ToLower(item.Title)
			if !seen[key] {
				seen[key] = true
				found = append(found, item)
			}
		}
	}

	// A partial answer is not kept: the missing source may be back next time.
	if complete {
		w.mu.Lock()
		if len(w.cache) >= cacheMax {
			clear(w.cache)
		}
		w.cache[term] = cached{references: found, expires: w.now().Add(cacheTTL)}
		w.mu.Unlock()
	}
	return found
}

func (w *Web) works(ctx context.Context, term, filter string, limit int) ([]Reference, error) {
	query := url.Values{}
	query.Set("filter", `title.search:"`+titlePhrase(term)+`",`+openAlexFields+",is_retracted:false,"+filter)
	query.Set("sort", "cited_by_count:desc")
	query.Set("per-page", fmt.Sprint(limit))
	query.Set("select", "id,doi,title,publication_year,authorships,abstract_inverted_index")
	if w.apiKey != "" {
		query.Set("api_key", w.apiKey)
	}

	var body struct {
		Results []struct {
			ID          string `json:"id"`
			DOI         string `json:"doi"`
			Title       string `json:"title"`
			Year        int    `json:"publication_year"`
			Authorships []struct {
				Author struct {
					Name string `json:"display_name"`
				} `json:"author"`
			} `json:"authorships"`
			Abstract map[string][]int `json:"abstract_inverted_index"`
		} `json:"results"`
	}
	if err := w.get(ctx, w.openAlexURL+"?"+query.Encode(), &body); err != nil {
		return nil, err
	}

	references := make([]Reference, 0, len(body.Results))
	for _, work := range body.Results {
		link := work.DOI
		if link == "" {
			link = work.ID
		}
		if work.Title == "" || !strings.HasPrefix(link, "https://") {
			continue
		}
		authors := ""
		if len(work.Authorships) > 0 {
			authors = work.Authorships[0].Author.Name
			switch {
			case len(work.Authorships) == 2:
				authors += " & " + work.Authorships[1].Author.Name
			case len(work.Authorships) > 2:
				authors += " et al."
			}
		}
		references = append(references, Reference{
			Title:   work.Title,
			Authors: authors,
			Year:    work.Year,
			URL:     link,
			Summary: shorten(abstractText(work.Abstract)),
		})
	}
	return references, nil
}

func (w *Web) overview(ctx context.Context, term string) ([]Reference, error) {
	query := url.Values{}
	query.Set("action", "query")
	query.Set("format", "json")
	query.Set("generator", "search")
	query.Set("gsrsearch", term)
	query.Set("gsrlimit", "1")
	query.Set("prop", "extracts|info")
	query.Set("inprop", "url")
	query.Set("exintro", "1")
	query.Set("explaintext", "1")

	var body struct {
		Query struct {
			Pages map[string]struct {
				Title   string `json:"title"`
				URL     string `json:"fullurl"`
				Extract string `json:"extract"`
			} `json:"pages"`
		} `json:"query"`
	}
	if err := w.get(ctx, w.wikipediaURL+"?"+query.Encode(), &body); err != nil {
		return nil, err
	}
	for _, page := range body.Query.Pages {
		// Full text search always finds something; keep it only when the
		// article is about the term.
		if strings.HasPrefix(page.URL, "https://") && about(page.Title, term) {
			return []Reference{{
				Title:   page.Title,
				Authors: "Wikipedia",
				URL:     page.URL,
				Summary: shorten(page.Extract),
			}}, nil
		}
	}
	return nil, nil
}

func (w *Web) get(ctx context.Context, address string, into any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "reference-lookup/1.0")
	response, err := w.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("reference source returned %d", response.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(response.Body, maxBody)).Decode(into)
}

// titlePhrase drops a closing word such as "fallacy" or "theory": the founding
// work is often titled without it.
func titlePhrase(term string) string {
	for _, suffix := range []string{" fallacy", " effect", " theory", " pattern", " model"} {
		if short, cut := strings.CutSuffix(term, suffix); cut && strings.ContainsAny(short, " -") {
			return short
		}
	}
	return term
}

// about reports whether title holds at least half of the term's longer words.
func about(title, term string) bool {
	title = strings.ToLower(title)
	long, held := 0, 0
	for _, word := range strings.FieldsFunc(strings.ToLower(term), func(r rune) bool { return r == ' ' || r == '-' }) {
		if len(word) >= 4 {
			long++
			if strings.Contains(title, word) {
				held++
			}
		}
	}
	return held > 0 && held*2 >= long
}

// abstractText rebuilds an abstract from OpenAlex's word positions.
func abstractText(index map[string][]int) string {
	type placed struct {
		at   int
		word string
	}
	var words []placed
	for word, positions := range index {
		for _, at := range positions {
			words = append(words, placed{at, word})
		}
	}
	sort.Slice(words, func(i, j int) bool { return words[i].at < words[j].at })
	text := make([]string, len(words))
	for i, word := range words {
		text[i] = word.word
	}
	return strings.Join(text, " ")
}

func shorten(text string) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) <= maxSummaryRunes {
		return string(runes)
	}
	return string(runes[:maxSummaryRunes]) + "…"
}

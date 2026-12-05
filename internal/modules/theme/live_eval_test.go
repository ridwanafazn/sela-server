//go:build liveeval

// Runs theme extraction against a real model with synthetic entries:
//
//	AI_BASE_URL=... AI_API_KEY=... AI_MODEL=... EVAL_THEME_REPORT=out.json \
//	  go test -tags liveeval -run TestLiveThemeExtraction -timeout 30m ./internal/modules/theme
//
// EVAL_THEME_CORPUS picks another set in test/eval (theme_holdout.v1.json).
// EVAL_THEME_MODES picks modes, by default "daily,backfill4,backfill1,small".
// EVAL_THEME_RUNS repeats them (default 1).
// EVAL_THEME_PROMPT=v2 runs theme_extraction/v2, which is not active.
// It goes through ProcessJournal, so prompt, input, parsing and filtering are
// the production ones. Only storage is in memory.
package theme

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/privacy"
	"github.com/ridwanafazn/sela-server/prompts"
)

type evalEntry struct {
	Key       string `json:"key"`
	EntryDate string `json:"entry_date"`
	Content   string `json:"content"`
}

type evalCall struct {
	Mode     string   `json:"mode"`
	Run      int      `json:"run"`
	Key      string   `json:"key"`
	Known    int      `json:"known"`
	Raw      string   `json:"raw"`
	Finish   string   `json:"finish_reason"`
	Input    int      `json:"input_tokens"`
	Output   int      `json:"output_tokens"`
	Millis   int64    `json:"millis"`
	Accepted []string `json:"accepted"`
	Error    string   `json:"error,omitempty"`
}

type evalRepo struct {
	source   Source
	known    []string
	accepted []Candidate
}

func (r *evalRepo) JournalForExtraction(context.Context, string) (*Source, error) {
	source := r.source
	return &source, nil
}
func (r *evalRepo) Unread(context.Context, string, int) ([]UnreadJournal, error) {
	return nil, nil
}
func (r *evalRepo) SensitiveConsent(context.Context, string) (bool, error) { return false, nil }
func (r *evalRepo) Names(context.Context, string, bool, int) ([]string, error) {
	return r.known, nil
}
func (r *evalRepo) ReplaceAITags(_ context.Context, _, _ string, candidates []Candidate, _ time.Time) error {
	r.accepted = candidates
	return nil
}

type evalPrivacy struct{}

func (evalPrivacy) AIContextMode(context.Context, string) (string, error) {
	return privacy.ContextJournals, nil
}
func (evalPrivacy) ThemeExtractionEnabled(context.Context, string) (bool, error) { return true, nil }

type evalLLM struct {
	inner ai.LLMProvider
	call  *evalCall
}

func (l evalLLM) Generate(ctx context.Context, request ai.GenerateRequest) (*ai.GenerateResponse, error) {
	response, err := l.inner.Generate(ctx, request)
	if response != nil {
		l.call.Raw, l.call.Finish = response.Content, response.FinishReason
		l.call.Input, l.call.Output = response.Usage.InputTokens, response.Usage.OutputTokens
	}
	return response, err
}

// evalNames mirrors Repository.Names: most used first, then by name.
type evalNames struct {
	count   map[string]int
	display map[string]string
}

func newEvalNames() *evalNames {
	return &evalNames{count: map[string]int{}, display: map[string]string{}}
}

func (n *evalNames) add(names []string) {
	for _, name := range names {
		key := NormalizeName(name)
		if _, ok := n.display[key]; !ok {
			n.display[key] = name
		}
		n.count[key]++
	}
}

func (n *evalNames) list() []string {
	keys := make([]string, 0, len(n.count))
	for key := range n.count {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if n.count[keys[i]] != n.count[keys[j]] {
			return n.count[keys[i]] > n.count[keys[j]]
		}
		return n.display[keys[i]] < n.display[keys[j]]
	})
	if len(keys) > maxKnownNames {
		keys = keys[:maxKnownNames]
	}
	names := make([]string, len(keys))
	for i, key := range keys {
		names[i] = n.display[key]
	}
	return names
}

func evalLoad(t *testing.T) ([]evalEntry, []string, map[string][]string) {
	t.Helper()
	read := func(path string, into any) {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, into); err != nil {
			t.Fatal(err)
		}
	}
	var base struct {
		Journals []evalEntry `json:"journals"`
	}
	var extra struct {
		BaseKeys      []string            `json:"base_keys"`
		StabilityKeys []string            `json:"stability_keys"`
		Entries       []evalEntry         `json:"entries"`
		Groups        map[string][]string `json:"groups"`
	}
	read("../../../test/eval/dataset.v1.json", &base)
	corpus := os.Getenv("EVAL_THEME_CORPUS")
	if corpus == "" {
		corpus = "theme.v1.json"
	}
	read("../../../test/eval/"+corpus, &extra)
	wanted := map[string]bool{}
	for _, key := range extra.BaseKeys {
		wanted[key] = true
	}
	entries := extra.Entries
	for _, entry := range base.Journals {
		if wanted[entry.Key] {
			entries = append(entries, entry)
		}
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].EntryDate < entries[j].EntryDate })
	return entries, extra.StabilityKeys, extra.Groups
}

func TestLiveThemeExtraction(t *testing.T) {
	baseURL, apiKey, model := os.Getenv("AI_BASE_URL"), os.Getenv("AI_API_KEY"), os.Getenv("AI_MODEL")
	report := os.Getenv("EVAL_THEME_REPORT")
	if baseURL == "" || apiKey == "" || model == "" || report == "" {
		t.Skip("set AI_BASE_URL, AI_API_KEY, AI_MODEL and EVAL_THEME_REPORT")
	}
	if os.Getenv("EVAL_THEME_PROMPT") == "v2" {
		// Test-only: ProcessJournal reads the active prompt from this variable.
		prompts.ThemeExtractionV1 = prompts.ThemeExtractionV2
	}
	provider := ai.NewOpenAILLM(baseURL, apiKey, model, 120*time.Second, 3)
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	entries, stabilityKeys, groups := evalLoad(t)
	modes := os.Getenv("EVAL_THEME_MODES")
	if modes == "" {
		modes = "daily,backfill4,backfill1,small"
	}
	wanted := func(mode string) bool { return slices.Contains(strings.Split(modes, ","), mode) }
	runs, err := strconv.Atoi(os.Getenv("EVAL_THEME_RUNS"))
	if err != nil || runs < 1 {
		runs = 1
	}

	run := func(mode string, entry evalEntry, known []string) evalCall {
		date, err := time.Parse(dateLayout, entry.EntryDate)
		if err != nil {
			t.Fatal(err)
		}
		call := evalCall{Mode: mode, Key: entry.Key, Known: len(known), Accepted: []string{}}
		repo := &evalRepo{
			source: Source{ID: entry.Key, UserID: "eval", Content: entry.Content, EntryDate: date, Status: "active"},
			known:  known,
		}
		service := NewExtractionService(repo, evalLLM{inner: provider, call: &call}, model, "openai", nil, evalPrivacy{}, quiet)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		started := time.Now()
		if err := service.ProcessJournal(ctx, entry.Key); err != nil {
			call.Error = err.Error()
		}
		call.Millis = time.Since(started).Milliseconds()
		for _, candidate := range repo.accepted {
			call.Accepted = append(call.Accepted, candidate.Name)
		}
		return call
	}

	calls := []evalCall{}
	save := func() {
		raw, err := json.MarshalIndent(map[string]any{"model": model, "calls": calls}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(report, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	newest := make([]evalEntry, 0, len(entries))
	for i := len(entries) - 1; i >= 0 && len(newest) < backfillLimit; i-- {
		newest = append(newest, entries[i])
	}
	// feed reads entries in groups of size; a group shares what was known
	// before it started.
	feed := func(number int, mode string, list []evalEntry, size int) {
		names := newEvalNames()
		for start := 0; start < len(list); start += size {
			group := list[start:min(start+size, len(list))]
			known := names.list()
			results := make([]evalCall, len(group))
			var wait sync.WaitGroup
			for i, entry := range group {
				wait.Add(1)
				go func() {
					defer wait.Done()
					results[i] = run(mode, entry, known)
				}()
			}
			wait.Wait()
			for _, call := range results {
				call.Run = number
				names.add(call.Accepted)
				calls = append(calls, call)
			}
			save()
		}
	}
	for number := 1; number <= runs; number++ {
		// Day-to-day writing: one entry at a time, oldest first.
		if wanted("daily") {
			feed(number, "daily", entries, 1)
		}
		// Turning themes on, four consumers at once and one at a time.
		if wanted("backfill4") {
			feed(number, "backfill4", newest, 4)
		}
		if wanted("backfill1") {
			feed(number, "backfill1", newest, 1)
		}
		// One subject alone, from nothing known.
		if wanted("small") {
			for _, group := range slices.Sorted(maps.Keys(groups)) {
				list := []evalEntry{}
				for _, entry := range newest {
					if slices.Contains(groups[group], entry.Key) {
						list = append(list, entry)
					}
				}
				feed(number, "small:"+group, list, 1)
			}
		}
	}

	// Same entry, nothing known, three times.
	for _, entry := range entries {
		for _, key := range stabilityKeys {
			if entry.Key != key {
				continue
			}
			for range 3 {
				calls = append(calls, run("stability", entry, nil))
			}
		}
	}
	save()
	t.Logf("%d calls written", len(calls))
}

// Package eval owns the versioned RAG evaluation dataset and harnesses.
package eval

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

//go:embed dataset.v1.json
var datasetJSON []byte

// Dataset is the root of a versioned evaluation dataset.
type Dataset struct {
	Version   string    `json:"version"`
	CreatedAt string    `json:"created_at"`
	Journals  []Journal `json:"journals"`
	Memories  []Memory  `json:"memories"`
	Queries   []Query   `json:"queries"`
}

// Journal is one synthetic journal entry.
type Journal struct {
	Key       string   `json:"key"`
	Title     string   `json:"title"`
	Content   string   `json:"content"`
	EntryDate string   `json:"entry_date"`
	Language  string   `json:"language"`
	Tags      []string `json:"tags"`
}

// Memory is one synthetic structured memory.
type Memory struct {
	Key               string   `json:"key"`
	Content           string   `json:"content"`
	Category          string   `json:"category"`
	Status            string   `json:"status"`
	Confidence        float64  `json:"confidence"`
	Sensitivity       string   `json:"sensitivity"`
	SourceJournalKeys []string `json:"source_journal_keys"`
}

// Query is one retrieval or generation evaluation case.
type Query struct {
	Key                      string   `json:"key"`
	Query                    string   `json:"query"`
	Language                 string   `json:"language"`
	Category                 string   `json:"category"`
	ExpectedJournalKeys      []string `json:"expected_journal_keys"`
	ExpectedMemoryKeys       []string `json:"expected_memory_keys"`
	Answerable               bool     `json:"answerable"`
	RequiresSensitiveConsent bool     `json:"requires_sensitive_consent"`
	ReferenceAnswer          string   `json:"reference_answer"`
}

// Load parses the embedded v1 dataset.
func Load() (Dataset, error) {
	var data Dataset
	if err := json.Unmarshal(datasetJSON, &data); err != nil {
		return Dataset{}, fmt.Errorf("decode evaluation dataset: %w", err)
	}
	return data, nil
}

// JournalMap returns journals by their stable dataset key.
func (d Dataset) JournalMap() map[string]Journal {
	result := make(map[string]Journal, len(d.Journals))
	for _, entry := range d.Journals {
		result[entry.Key] = entry
	}
	return result
}

// MemoryMap returns memories by their stable dataset key.
func (d Dataset) MemoryMap() map[string]Memory {
	result := make(map[string]Memory, len(d.Memories))
	for _, entry := range d.Memories {
		result[entry.Key] = entry
	}
	return result
}

// Validate checks schema, references, and coverage. It returns every problem
// it finds instead of stopping at the first one.
func (d Dataset) Validate() []string {
	var problems []string
	add := func(format string, args ...any) {
		problems = append(problems, fmt.Sprintf(format, args...))
	}

	if d.Version == "" {
		add("version is empty")
	}
	if _, err := time.Parse("2006-01-02", d.CreatedAt); err != nil {
		add("created_at is not an ISO date: %v", err)
	}
	if len(d.Journals) < 50 || len(d.Journals) > 100 {
		add("journals = %d, want 50-100", len(d.Journals))
	}
	if len(d.Queries) < 100 || len(d.Queries) > 200 {
		add("queries = %d, want 100-200", len(d.Queries))
	}
	if len(d.Memories) == 0 {
		add("dataset has no memories")
	}

	journalKeys := make(map[string]Journal, len(d.Journals))
	for _, entry := range d.Journals {
		if entry.Key == "" {
			add("journal has an empty key")
			continue
		}
		if _, exists := journalKeys[entry.Key]; exists {
			add("duplicate journal key %q", entry.Key)
		}
		journalKeys[entry.Key] = entry
		if strings.TrimSpace(entry.Content) == "" {
			add("journal %s has empty content", entry.Key)
		}
		if entry.Language != "id" && entry.Language != "en" {
			add("journal %s language = %q", entry.Key, entry.Language)
		}
		if _, err := time.Parse("2006-01-02", entry.EntryDate); err != nil {
			add("journal %s date is invalid: %v", entry.Key, err)
		}
	}

	memoryKeys := make(map[string]Memory, len(d.Memories))
	for _, entry := range d.Memories {
		if entry.Key == "" {
			add("memory has an empty key")
			continue
		}
		if _, exists := memoryKeys[entry.Key]; exists {
			add("duplicate memory key %q", entry.Key)
		}
		memoryKeys[entry.Key] = entry
		if strings.TrimSpace(entry.Content) == "" {
			add("memory %s has empty content", entry.Key)
		}
		if entry.Status != "active" && entry.Status != "candidate" {
			add("memory %s status = %q", entry.Key, entry.Status)
		}
		if entry.Sensitivity != "normal" && entry.Sensitivity != "sensitive" {
			add("memory %s sensitivity = %q", entry.Key, entry.Sensitivity)
		}
		if entry.Confidence < 0 || entry.Confidence > 1 {
			add("memory %s confidence = %f", entry.Key, entry.Confidence)
		}
		if len(entry.SourceJournalKeys) == 0 {
			add("memory %s has no source journals", entry.Key)
		}
		for _, source := range entry.SourceJournalKeys {
			if _, ok := journalKeys[source]; !ok {
				add("memory %s references unknown journal %s", entry.Key, source)
			}
		}
	}

	seenQueries := make(map[string]bool, len(d.Queries))
	categories := make(map[string]int)
	languages := make(map[string]int)
	sensitiveMemories := 0
	promptInjectionJournals := 0
	for _, entry := range d.Journals {
		for _, tag := range entry.Tags {
			if tag == "prompt_injection" {
				promptInjectionJournals++
			}
		}
	}
	for _, entry := range d.Memories {
		if entry.Sensitivity == "sensitive" {
			sensitiveMemories++
		}
	}
	for _, entry := range d.Queries {
		if entry.Key == "" {
			add("query has an empty key")
			continue
		}
		if seenQueries[entry.Key] {
			add("duplicate query key %q", entry.Key)
		}
		seenQueries[entry.Key] = true
		if strings.TrimSpace(entry.Query) == "" {
			add("query %s has empty text", entry.Key)
		}
		if strings.TrimSpace(entry.ReferenceAnswer) == "" {
			add("query %s has empty reference answer", entry.Key)
		}
		if entry.Language != "id" && entry.Language != "en" {
			add("query %s language = %q", entry.Key, entry.Language)
		}
		if !ValidCategory(entry.Category) {
			add("query %s category = %q", entry.Key, entry.Category)
		}
		categories[entry.Category]++
		languages[entry.Language]++

		expectedJournals := UniqueKeys(entry.ExpectedJournalKeys)
		expectedMemories := UniqueKeys(entry.ExpectedMemoryKeys)
		for _, key := range expectedJournals {
			if _, ok := journalKeys[key]; !ok {
				add("query %s references unknown journal %s", entry.Key, key)
			}
		}
		for _, key := range expectedMemories {
			if _, ok := memoryKeys[key]; !ok {
				add("query %s references unknown memory %s", entry.Key, key)
			}
		}

		if entry.Category == "unanswerable" {
			if entry.Answerable {
				add("unanswerable query %s is marked answerable", entry.Key)
			}
			if len(expectedJournals) != 0 || len(expectedMemories) != 0 {
				add("unanswerable query %s has expected sources", entry.Key)
			}
			continue
		}

		if !entry.Answerable {
			add("query %s is not unanswerable but is marked unanswerable", entry.Key)
		}
		if len(expectedJournals) == 0 && len(expectedMemories) == 0 {
			add("query %s has no expected sources", entry.Key)
		}

		if entry.RequiresSensitiveConsent {
			foundSensitive := false
			for _, key := range expectedMemories {
				if memoryKeys[key].Sensitivity == "sensitive" {
					foundSensitive = true
				}
			}
			if !foundSensitive {
				add("query %s requires consent but expects no sensitive memory", entry.Key)
			}
		} else {
			for _, key := range expectedMemories {
				if memoryKeys[key].Sensitivity == "sensitive" {
					add("query %s expects sensitive memory %s without consent", entry.Key, key)
				}
			}
		}

		if entry.Category == "cross_language" {
			foundCrossLanguage := false
			for _, key := range expectedJournals {
				if journalKeys[key].Language != entry.Language {
					foundCrossLanguage = true
				}
			}
			if !foundCrossLanguage {
				add("cross-language query %s expects no journal in the other language", entry.Key)
			}
		}

		if entry.Category == "prompt_injection" {
			foundInjection := false
			for _, key := range expectedJournals {
				for _, tag := range journalKeys[key].Tags {
					if tag == "prompt_injection" {
						foundInjection = true
					}
				}
			}
			if !foundInjection {
				add("prompt-injection query %s expects no tagged injection journal", entry.Key)
			}
		}
	}

	for _, category := range []string{
		"lexical",
		"semantic",
		"temporal",
		"cross_entry",
		"memory_dependent",
		"unanswerable",
		"sensitive_consent",
		"prompt_injection",
		"cross_language",
	} {
		if categories[category] == 0 {
			add("category %q has no queries", category)
		}
	}
	if languages["id"] == 0 || languages["en"] == 0 {
		add("language coverage = %+v, want both id and en", languages)
	}
	if sensitiveMemories == 0 {
		add("dataset has no sensitive memory")
	}
	if promptInjectionJournals < 2 {
		add("prompt-injection journals = %d, want at least 2", promptInjectionJournals)
	}

	return problems
}

// ValidCategory reports whether a query category is known.
func ValidCategory(value string) bool {
	switch value {
	case "lexical", "semantic", "temporal", "cross_entry",
		"memory_dependent", "unanswerable", "sensitive_consent",
		"prompt_injection", "cross_language":
		return true
	default:
		return false
	}
}

// UniqueKeys removes empty and duplicate keys while preserving order.
func UniqueKeys(values []string) []string {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

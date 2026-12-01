// Package queryunderstanding provides deterministic intent classification and
// conservative resolution of short follow-up questions.
package queryunderstanding

import (
	"strings"
	"time"

	"github.com/ridwanafazn/sela-server/internal/shared/textquery"
	"github.com/ridwanafazn/sela-server/internal/shared/timequery"
)

// Intent is a coarse retrieval intent.
type Intent string

const (
	IntentFactual  Intent = "factual"
	IntentTemporal Intent = "temporal"
	IntentMemory   Intent = "memory"
	IntentEmotion  Intent = "emotional_support"
)

// SynthesisJournalLimit is the journal retrieval depth for list, pattern, and
// relationship questions. These questions benefit from more candidate sources
// than a single-fact lookup, while memory depth stays unchanged.
const SynthesisJournalLimit = 12

// synthesisMarkers are conservative phrases for cross-entry/list questions.
// They intentionally do not match simple lookups such as "Apa yang saya tulis
// tentang lari?".
var synthesisMarkers = []string{
	"apa yang membantu",
	"apa yang saya lakukan",
	"apa tanda-tanda",
	"tanda-tanda",
	"hubungan antara",
	"bagaimana hubungan",
	"what helps",
	"what patterns",
	"what do i do",
}

// IsSynthesisQuery reports whether a question asks for a list, pattern, or
// relationship across entries. It is deterministic and does not call a model.
func IsSynthesisQuery(query string) bool {
	lower := strings.ToLower(query)
	for _, marker := range synthesisMarkers {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

var memoryTerms = map[string]bool{
	"ingat": true, "mengingat": true, "remember": true, "memory": true,
	"preferensi": true, "preference": true, "biasanya": true, "usually": true,
	"kebiasaan": true, "habit": true, "tujuan": true, "goal": true,
}

var emotionTerms = map[string]bool{
	"sedih": true, "cemas": true, "stres": true, "stress": true, "marah": true,
	"takut": true, "kesepian": true, "lonely": true, "overwhelmed": true,
	"anxious": true, "sad": true, "angry": true,
}

var ambiguousTerms = map[string]bool{
	"itu": true, "tadi": true, "tersebut": true, "gimana": true, "bagaimana": true,
	"that": true, "it": true, "this": true, "those": true, "these": true,
}

// Classify returns a coarse intent without an LLM call.
func Classify(query string, now time.Time) Intent {
	if timequery.Parse(query, now, time.UTC).Matched {
		return IntentTemporal
	}
	for _, term := range textquery.Terms(query, textquery.MaxTerms) {
		if memoryTerms[term] {
			return IntentMemory
		}
		if emotionTerms[term] {
			return IntentEmotion
		}
	}
	return IntentFactual
}

// Resolve expands a short or pronoun-heavy follow-up with the previous user
// message. It never invents terms and returns the original query when the
// context is not clearly needed.
func Resolve(query, previous string) string {
	current := strings.TrimSpace(query)
	previous = strings.TrimSpace(previous)
	if current == "" || previous == "" {
		return current
	}

	terms := textquery.Terms(current, textquery.MaxTerms)
	if len(terms) >= 2 {
		ambiguous := false
		for _, term := range terms {
			if ambiguousTerms[term] {
				ambiguous = true
				break
			}
		}
		if !ambiguous {
			return current
		}
	}
	return previous + " " + current
}

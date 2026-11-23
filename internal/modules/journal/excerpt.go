package journal

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ridwanafazn/sela-server/internal/shared/textquery"
	"github.com/ridwanafazn/sela-server/internal/shared/tokenbudget"
)

// DefaultExcerptTokens bounds one journal excerpt in the Companion prompt.
const DefaultExcerptTokens = 450

// BuildExcerpt returns a bounded, query-centered excerpt. Byte offsets are
// used when they point to a valid chunk; otherwise the whole content is used
// and the excerpt is centered on the earliest query term.
func BuildExcerpt(content string, startOffset, endOffset int, query string, maxTokens int) string {
	if maxTokens <= 0 {
		maxTokens = DefaultExcerptTokens
	}

	text := content
	if startOffset >= 0 && endOffset > startOffset && endOffset <= len(content) {
		chunk := content[startOffset:endOffset]
		if utf8.ValidString(chunk) {
			text = chunk
		}
	}
	if strings.TrimSpace(text) == "" {
		return ""
	}

	terms := textquery.Terms(query, textquery.MaxTerms)
	runes := []rune(text)
	matchRune := -1
	for _, term := range terms {
		termRunes := []rune(strings.ToLower(term))
		if len(termRunes) == 0 {
			continue
		}
		for index := 0; index+len(termRunes) <= len(runes); index++ {
			matched := true
			for offset, want := range termRunes {
				if unicode.ToLower(runes[index+offset]) != want {
					matched = false
					break
				}
			}
			if matched {
				if matchRune < 0 || index < matchRune {
					matchRune = index
				}
				break
			}
		}
	}

	if matchRune < 0 {
		return tokenbudget.TruncateToTokens(text, maxTokens)
	}

	window := maxTokens * 2
	if window < 80 {
		window = 80
	}
	start := matchRune - window/3
	if start < 0 {
		start = 0
	}
	end := start + window
	if end > len(runes) {
		end = len(runes)
		start = end - window
		if start < 0 {
			start = 0
		}
	}

	windowText := string(runes[start:end])
	if tokenbudget.Estimate(windowText) <= maxTokens {
		return windowText
	}

	// Keep the matched passage first, then prepend as much left context as
	// fits. This avoids truncating from the start and losing the match in
	// non-ASCII text.
	right := tokenbudget.TruncateToTokens(string(runes[matchRune:end]), maxTokens)
	remaining := maxTokens - tokenbudget.Estimate(right)
	if remaining <= 0 {
		return right
	}
	left := tokenbudget.TruncateToTokens(string(runes[start:matchRune]), remaining)
	return left + right
}

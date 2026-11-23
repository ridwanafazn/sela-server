// Package tokenbudget provides a conservative token estimate for prompt
// budgeting when a provider tokenizer is not available.
package tokenbudget

import "unicode/utf8"

// Estimate approximates tokens for mixed English/Indonesian and non-ASCII
// text. ASCII text is estimated at four characters per token; non-ASCII text
// is estimated at two characters per token to stay conservative.
func Estimate(text string) int {
	if text == "" {
		return 0
	}
	ascii, nonASCII := 0, 0
	for _, value := range text {
		if value < utf8.RuneSelf {
			ascii++
		} else {
			nonASCII++
		}
	}
	tokens := ascii/4 + nonASCII/2
	if tokens < 1 {
		return 1
	}
	return tokens
}

// TruncateToTokens returns the longest prefix whose estimated token count fits
// within maxTokens. It does not split a rune.
func TruncateToTokens(text string, maxTokens int) string {
	if maxTokens <= 0 {
		return ""
	}
	if Estimate(text) <= maxTokens {
		return text
	}

	runes := []rune(text)
	low, high := 0, len(runes)
	for low < high {
		mid := (low + high + 1) / 2
		if Estimate(string(runes[:mid])) <= maxTokens {
			low = mid
		} else {
			high = mid - 1
		}
	}
	return string(runes[:low])
}

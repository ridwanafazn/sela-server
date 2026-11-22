// Package prompttext contains shared helpers for inserting untrusted user
// content into prompts.
package prompttext

import (
	"strings"
)

var escaper = strings.NewReplacer(
	"&", "&amp;",
	"<", "&lt;",
	">", "&gt;",
)

// Escape neutralizes characters that could break prompt delimiters or create
// new tags. It must be used for every piece of user-authored content inserted
// into a prompt.
func Escape(text string) string {
	return escaper.Replace(text)
}

// TruncateRunes truncates text to at most max runes without splitting a rune.
func TruncateRunes(text string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= max {
		return text
	}
	return string(runes[:max])
}

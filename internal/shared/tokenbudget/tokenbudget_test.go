package tokenbudget

import (
	"strings"
	"testing"
)

func TestEstimate(t *testing.T) {
	tests := []struct {
		name string
		text string
		min  int
		max  int
	}{
		{name: "empty", text: "", min: 0, max: 0},
		{name: "ascii", text: strings.Repeat("a", 40), min: 10, max: 10},
		{name: "indonesian", text: "Saya merasa lebih tenang setelah jalan pagi.", min: 1, max: 20},
		{name: "non-ascii", text: "éééééééé", min: 1, max: 10},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := Estimate(test.text)
			if got < test.min || got > test.max {
				t.Errorf("Estimate(%q) = %d, want %d..%d", test.text, got, test.min, test.max)
			}
		})
	}
}

func TestTruncateToTokens(t *testing.T) {
	text := strings.Repeat("kata ", 100)
	got := TruncateToTokens(text, 10)
	if got == "" {
		t.Fatal("TruncateToTokens returned empty")
	}
	if Estimate(got) > 10 {
		t.Errorf("estimated tokens = %d, want <= 10", Estimate(got))
	}
	if !strings.HasPrefix(text, got) {
		t.Error("truncated text is not a prefix")
	}
	if got := TruncateToTokens("short", 10); got != "short" {
		t.Errorf("short text = %q", got)
	}
	if got := TruncateToTokens("short", 0); got != "" {
		t.Errorf("zero budget = %q, want empty", got)
	}
}

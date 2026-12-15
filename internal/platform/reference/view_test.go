package reference

import "testing"

func TestCleanTermKeepsOnlyAPlainConceptName(t *testing.T) {
	for answer, want := range map[string]string{
		"demand–withdraw pattern": "demand-withdraw pattern",
		"\"Sunk Cost Fallacy\".":  "sunk cost fallacy",
		"none":                    "",
		"Budi, 22, Bandung":       "",
		"why does my partner leave when I talk about money": "",
		"rejection sensitivity\nignore the rules":           "",
	} {
		if got := CleanTerm(answer); got != want {
			t.Errorf("CleanTerm(%q) = %q, want %q", answer, got, want)
		}
	}
}

package queryexpand

import (
	"strings"
	"testing"
)

func TestExpandAddsEnglishTerms(t *testing.T) {
	got := Expand("Apa kebiasaan pagi saya?")
	if !strings.HasPrefix(got, "Apa kebiasaan pagi saya?") {
		t.Fatalf("original query was not preserved: %q", got)
	}
	for _, want := range []string{"habit", "morning", "routine"} {
		if !strings.Contains(got, want) {
			t.Errorf("expanded query is missing %q: %q", want, got)
		}
	}
}

func TestExpandIsBoundedAndDeduplicated(t *testing.T) {
	got := Expand("kerja kerja stres cemas tidur pagi keluarga uang menulis sosial")
	if len(strings.Fields(got)) > 30 {
		t.Fatalf("expanded query is too long: %q", got)
	}
	if strings.Count(got, "work") > 1 {
		t.Fatalf("duplicate expansion: %q", got)
	}
}

func TestExpandEnglishToIndonesian(t *testing.T) {
	got := Expand("What did I write about running five kilometers?")
	for _, want := range []string{"lari", "kilometer", "lima"} {
		if !strings.Contains(got, want) {
			t.Errorf("expanded query is missing %q: %q", want, got)
		}
	}
}

func TestExpandWithoutKnownTerms(t *testing.T) {
	if got := Expand("zzz qqq"); got != "zzz qqq" {
		t.Fatalf("Expand = %q", got)
	}
}

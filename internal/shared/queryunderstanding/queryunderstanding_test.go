package queryunderstanding

import (
	"testing"
	"time"
)

func TestClassify(t *testing.T) {
	now := time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		query string
		want  Intent
	}{
		{"October 2026", IntentTemporal},
		{"Apa preferensi komunikasi saya?", IntentMemory},
		{"Aku merasa cemas dan sedih", IntentEmotion},
		{"Apa yang saya tulis tentang lari?", IntentFactual},
	}
	for _, test := range tests {
		if got := Classify(test.query, now); got != test.want {
			t.Errorf("Classify(%q) = %s, want %s", test.query, got, test.want)
		}
	}
}

func TestResolveShortFollowUp(t *testing.T) {
	got := Resolve("kalau itu gimana?", "Apa yang saya tulis tentang tidur?")
	if got != "Apa yang saya tulis tentang tidur? kalau itu gimana?" {
		t.Fatalf("Resolve = %q", got)
	}
	if got := Resolve("Apa tujuan lari saya?", "Apa yang saya tulis tentang tidur?"); got != "Apa tujuan lari saya?" {
		t.Fatalf("standalone query was rewritten: %q", got)
	}
}

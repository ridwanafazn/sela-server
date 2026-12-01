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

func TestIsSynthesisQuery(t *testing.T) {
	tests := []struct {
		query string
		want  bool
	}{
		{"Apa yang saya lakukan untuk merawat diri saat lelah?", true},
		{"Bagaimana hubungan antara tidur dan pekerjaan saya?", true},
		{"Apa tanda-tanda saya butuh istirahat dari kerja?", true},
		{"What helps me rest better?", true},
		{"What patterns show up when I withdraw?", true},
		{"What do I do when I feel overwhelmed socially?", true},
		{"Apa yang saya tulis tentang lari?", false},
		{"Apa preferensi komunikasi saya?", false},
		{"What did I write in September 2026?", false},
		{"How do work deadlines affect my sleep?", false},
		{"Apa yang membuat saya macet menulis?", false},
	}
	for _, test := range tests {
		if got := IsSynthesisQuery(test.query); got != test.want {
			t.Errorf("IsSynthesisQuery(%q) = %t, want %t", test.query, got, test.want)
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

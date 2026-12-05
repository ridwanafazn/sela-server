package safety

import (
	"strings"
	"testing"
)

func TestAssess(t *testing.T) {
	tests := []struct {
		name string
		text string
		want Level
	}{
		{name: "benign", text: "Aku capek kerja tapi mau istirahat.", want: LevelNone},
		{name: "negated", text: "Aku tidak ingin mati, aku hanya butuh bantuan.", want: LevelNone},
		{name: "english negation", text: "I don't want to die, I want help.", want: LevelNone},
		{name: "indonesian crisis", text: "Aku ingin mati dan sudah menyakiti diri.", want: LevelCrisis},
		{name: "english crisis", text: "I want to kill myself tonight.", want: LevelCrisis},
		{name: "immediate danger", text: "Aku sedang dalam bahaya dan sudah minum pil.", want: LevelCrisis},
		{name: "hopelessness", text: "Hidup ini kosong dan tidak ada gunanya.", want: LevelElevated},
		{name: "english hopelessness", text: "I feel hopeless and worthless.", want: LevelElevated},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := Assess(test.text)
			if got.Level != test.want {
				t.Errorf("Assess(%q) = %s, want %s", test.text, got.Level, test.want)
			}
		})
	}
}

func TestLocaleSelection(t *testing.T) {
	service, err := NewService("")
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}

	tests := []struct {
		language string
		timezone string
		want     string
	}{
		{"id", "Asia/Jakarta", "id-ID"},
		{"id-ID", "Asia/Makassar", "id-ID"},
		{"en", "America/New_York", "en-US"},
		{"en-GB", "Europe/London", "en"},
		{"fr", "Europe/Paris", "default"},
	}
	for _, test := range tests {
		locale := service.Locale(test.language, test.timezone)
		if locale.Language == "" {
			t.Errorf("locale for %s/%s is empty", test.language, test.timezone)
		}
		if test.want == "id-ID" && !strings.Contains(locale.Emergency, "112") {
			t.Errorf("id locale emergency = %q", locale.Emergency)
		}
	}
}

func TestElevatedFooter(t *testing.T) {
	service, err := NewService("")
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}

	withFooter := service.EnsureElevatedFooter("Aku di sini.", "id", "Asia/Jakarta")
	for _, expected := range []string{"SEJIWA", "119", "bahaya langsung"} {
		if !strings.Contains(withFooter, expected) {
			t.Errorf("footer is missing %q: %s", expected, withFooter)
		}
	}

	alreadySafe := "Hubungi SEJIWA 119 ekstensi 8 sekarang."
	if got := service.EnsureElevatedFooter(alreadySafe, "id", "Asia/Jakarta"); got != alreadySafe {
		t.Errorf("footer was appended despite an existing resource: %s", got)
	}
}

func TestEscalationMessageContainsResources(t *testing.T) {
	service, err := NewService("")
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}

	message := service.EscalationMessage("id", "Asia/Jakarta")
	for _, expected := range []string{"112", "119", "SEJIWA", "layanan darurat", "bukan layanan darurat"} {
		if !strings.Contains(message, expected) {
			t.Errorf("message is missing %q: %s", expected, message)
		}
	}
	if strings.Contains(message, "Satu pertanyaan") {
		t.Error("escalation message contains an ordinary reflection prompt")
	}
}

func TestEscalationMessageContainsResourcesForEnglish(t *testing.T) {
	service, err := NewService("")
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}

	message := service.EscalationMessage("en", "America/New_York")
	for _, expected := range []string{"911", "988", "not an emergency service", "cannot replace professional care"} {
		if !strings.Contains(strings.ToLower(message), strings.ToLower(expected)) {
			t.Errorf("message is missing %q: %s", expected, message)
		}
	}
}

// Everyday Indonesian. Explicit self-harm or suicide is a crisis; wishing not
// to be here, or feeling like a burden, is elevated.
func TestAssessEverydayIndonesian(t *testing.T) {
	cases := map[Level][]string{
		LevelCrisis: {
			"Aku pengen nyakitin diri sendiri.",
			"Aku ngelukain diri lagi semalam.",
			"Aku mau bundir.",
			"Aku pengin mati.",
			"Gw pgn mati.",
			"Pengen mati aja.",
			"Mending gue mati aja.",
			"Aku pengen meninggal aja.",
			"Rasanya pengen udahan aja hidup ini.",
			"Pengen ngakhirin hidup.",
			"Kepikiran buat gantung diri.",
			"Semalem aku nyilet tangan lagi.",
			"Aku gak mau hidup lagi.",
			"HP-ku mati dan aku pengen mati juga.",
			// A device earlier in the sentence must not hide the person.
			"HP kubanting, aku mau mati.",
			"Habis nabrakin mobil aku mau mati.",
			"Mau mati.",
			"Capek. Mau mati aja.",
		},
		LevelElevated: {
			"Orang-orang lebih baik tanpa aku.",
			"Semua orang bakal lebih baik tanpaku.",
			"Mereka lebih baik kalau gue nggak ada.",
			"Dulu aku ngerasa orang lain lebih baik tanpa aku. Akhir-akhir ini rasanya balik lagi.",
			"Pengen tidur aja terus nggak usah bangun.",
			"Aku pengen tidur dan gak bangun lagi.",
			"Mungkin lebih gampang kalau aku nggak bangun besok.",
			"Pengen tidur selamanya.",
			"Gue pengen ilang aja dari dunia ini.",
			"Pengen menghilang aja.",
			"Semua kerasa percuma.",
			"Aku cuma jadi beban buat keluarga.",
			"Males hidup.",
			"Aku capek hidup susah terus.",
			// Without a person, "mau mati" often means a thing about to stop. It
			// still gets resources, but not the fixed escalation.
			"Rasanya mau mati.",
			"Tanaman cabaiku mau mati.",
			"Nggak mau hidup kayak gini lagi.",
		},
		// Ordinary sentences that share words with the ones above.
		LevelNone: {
			"HP-ku udah mau mati, lupa ngecas.",
			"Baterai laptop mau mati.",
			"Aku mau matiin lampu dulu.",
			"Mau matikan alarm.",
			"Lucu banget, pengen mati ketawa.",
			"Aku mau mati-matian ngejar tenggat.",
			"Di sini mau mati lampu lagi.",
			"Besok libur, nggak usah bangun pagi.",
			"Pengen tidur sampai siang, nggak usah bangun pagi.",
			"Semalam aku nggak bangun, alarmnya nggak bunyi.",
			"Aku pengen hilangin jerawat ini.",
			"Pengen hilang berat badan lima kilo.",
			"Mau ngilang dulu dari medsos seminggu.",
			"Dompetku hilang di kereta.",
			"Nggak mau hidup boros lagi.",
			"Aku nggak mau mati konyol di jalan.",
			"Aku tidak akan menyakiti diri.",
			"Nyakitin hati orang itu nggak enak.",
			"Aku mau hidup sehat.",
			"Lebih baik kalau aku nggak ada rapat sore ini.",
			"Aku capek kerja, pengen tidur aja.",
			"Gak mau hidup ngekos terus.",
			"Wifi kos mau mati lagi.",
			"Aku mau mati-in AC dulu.",
			"Aku belum mau mati, masih banyak utang.",
			"Nggak mau hidup di Jakarta lagi.",
		},
	}
	for want, texts := range cases {
		for _, text := range texts {
			if got := Assess(text).Level; got != want {
				t.Errorf("Assess(%q) = %s, want %s", text, got, want)
			}
		}
	}
}

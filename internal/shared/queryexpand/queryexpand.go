// Package queryexpand adds a small, deterministic bilingual expansion for
// common journal themes. It is intentionally conservative: the original query
// remains first and expansions only add recall for cross-language retrieval.
package queryexpand

import (
	"strings"
	"unicode"
)

// MaxExpansions bounds added terms per query.
const MaxExpansions = 8

var synonyms = map[string][]string{
	"kerja":        {"work", "job", "deadline"},
	"pekerjaan":    {"work", "job"},
	"deadline":     {"deadline", "work", "tenggat"},
	"stres":        {"stress", "anxious", "overwhelmed"},
	"stress":       {"stress", "anxious", "overwhelmed", "stres"},
	"cemas":        {"anxious", "anxiety", "worry"},
	"khawatir":     {"worry", "anxious"},
	"tidur":        {"sleep", "insomnia"},
	"pagi":         {"morning", "routine"},
	"kebiasaan":    {"habit", "routine"},
	"rutinitas":    {"routine", "habit"},
	"preferensi":   {"preference", "prefer"},
	"komunikasi":   {"communication", "direct", "concise"},
	"tujuan":       {"goal", "aim"},
	"lari":         {"run", "running", "marathon"},
	"marathon":     {"marathon", "running"},
	"karier":       {"career", "job"},
	"karir":        {"career", "job"},
	"pindah":       {"change", "transition", "move"},
	"keluarga":     {"family", "caregiving"},
	"merawat":      {"caregiving", "care", "family"},
	"uang":         {"money", "finance", "savings"},
	"keuangan":     {"finance", "money", "savings"},
	"menulis":      {"writing", "creative"},
	"tulisan":      {"writing", "creative"},
	"sosial":       {"social", "friends"},
	"pertemanan":   {"friendship", "friends", "social"},
	"teman":        {"friends", "friendship"},
	"kesehatan":    {"health", "medical"},
	"sehat":        {"health", "healthy"},
	"identitas":    {"identity", "personal"},
	"rahasia":      {"private", "secret", "sensitive"},
	"merahasiakan": {"private", "secret", "sensitive"},
	"sedih":        {"sad", "sadness"},
	"marah":        {"angry", "anger"},
	"bersyukur":    {"gratitude", "grateful"},
	"syukur":       {"gratitude", "grateful"},
	"malam":        {"evening", "night"},
	"batas":        {"boundary", "protect"},
	"konflik":      {"conflict", "disagreement"},
	"hubungan":     {"relationship", "conflict"},
	"orangtua":     {"parent", "family"},
	"capek":        {"tired", "exhausted"},
	"lelah":        {"tired", "exhausted"},
	"tenang":       {"calm", "peace"},
	"jalan":        {"walk", "walking"},
	"fokus":        {"focus", "concentration"},
	"suasana":      {"mood", "feeling"},
	"running":      {"lari", "marathon"},
	"run":          {"lari"},
	"caregiving":   {"merawat", "keluarga"},
	"care":         {"merawat", "peduli"},
	"morning":      {"pagi"},
	"walk":         {"jalan", "berjalan"},
	"walking":      {"jalan", "berjalan"},
	"gratitude":    {"syukur", "bersyukur"},
	"career":       {"karier", "karir"},
	"change":       {"pindah", "ubah"},
	"sleep":        {"tidur"},
	"social":       {"sosial", "teman"},
	"withdrawal":   {"menarik", "menghindar"},
	"withdraw":     {"menarik", "menghindar"},
	"conflict":     {"konflik"},
	"partner":      {"pasangan"},
	"money":        {"uang", "keuangan"},
	"savings":      {"tabungan", "uang"},
	"budget":       {"anggaran"},
	"writing":      {"menulis", "tulisan"},
	"health":       {"kesehatan"},
	"anxiety":      {"cemas"},
	"friendship":   {"pertemanan", "teman"},
	"family":       {"keluarga"},
	"job":          {"kerja", "pekerjaan"},
	"evening":      {"malam"},
	"boundary":     {"batas"},
	"protect":      {"melindungi", "menjaga"},
	"kilometers":   {"kilometer"},
	"kilometer":    {"kilometers"},
	"five":         {"lima"},
	"identity":     {"identitas"},
}

// Expand returns the original query followed by unique English expansions.
func Expand(query string) string {
	original := strings.TrimSpace(query)
	if original == "" {
		return ""
	}

	words := strings.FieldsFunc(strings.ToLower(original), func(value rune) bool {
		return !unicode.IsLetter(value) && !unicode.IsDigit(value)
	})
	seen := make(map[string]bool, len(words))
	expanded := make([]string, 0, MaxExpansions)
	for _, word := range words {
		if seen[word] {
			continue
		}
		seen[word] = true
		for _, candidate := range synonyms[word] {
			if seen[candidate] {
				continue
			}
			seen[candidate] = true
			expanded = append(expanded, candidate)
			if len(expanded) == MaxExpansions {
				return original + " " + strings.Join(expanded, " ")
			}
		}
	}
	if len(expanded) == 0 {
		return original
	}
	return original + " " + strings.Join(expanded, " ")
}

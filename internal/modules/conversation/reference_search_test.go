package conversation

import "testing"

func TestSearchOnlyWhenAskedWhy(t *testing.T) {
	for message, want := range map[string]bool{
		"Kenapa ya dia diam?":           true,
		"ada teorinya gak":              true,
		"sumbernya mana":                true,
		"Why do I procrastinate?":       true,
		"Aku cuma mau cerita hari ini.": false,
		"Sumbang ide dong":              false,
	} {
		if got := asksForExplanation.MatchString(message); got != want {
			t.Errorf("asks(%q) = %v, want %v", message, got, want)
		}
	}
}

func TestNoSearchForSomeoneWhoOnlyWantsToBeHeard(t *testing.T) {
	for message, want := range map[string]bool{
		"Kenapa sih dia gitu, aku cuma mau cerita.": true,
		"I just need to vent, why is this so hard":  true,
		"Kenapa aku cuma bisa tidur pagi?":          false,
	} {
		if got := onlyWantsToBeHeard.MatchString(message); got != want {
			t.Errorf("heard(%q) = %v, want %v", message, got, want)
		}
	}
}

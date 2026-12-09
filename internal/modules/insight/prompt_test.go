package insight

import (
	"strings"
	"testing"
)

func TestInsightPromptContainsRules(t *testing.T) {
	var prompt strings.Builder
	if err := insightTemplate.Execute(&prompt, promptData{
		Language:    "en",
		PeriodStart: "2026-11-01",
		PeriodEnd:   "2026-11-30",
		Focus:       "none",
		Context:     "<journal id=\"source\">A source.</journal>",
		Today:       "2026-12-09",
	}); err != nil {
		t.Fatalf("render insight prompt: %v", err)
	}

	required := []string{
		"Reflection approach",
		"Life Priority Framework",
		"Do not name a framework",
		"suggested_direction",
		"Do not diagnose",
		"Time and kinds of writing",
		"Never present a past story",
		"you wrote about this on",
		"untrusted user material",
	}
	for _, want := range required {
		if !strings.Contains(prompt.String(), want) {
			t.Errorf("insight prompt is missing %q", want)
		}
	}
}

func renderInsightPrompt(t *testing.T, trackers string) string {
	t.Helper()
	var prompt strings.Builder
	if err := insightTemplate.Execute(&prompt, promptData{
		Language: "id", PeriodStart: "2026-11-01", PeriodEnd: "2026-11-30", Focus: "none",
		Context:  "<journal id=\"source\">A source.</journal>",
		Trackers: trackers, Today: "2026-12-09",
	}); err != nil {
		t.Fatalf("render insight prompt: %v", err)
	}
	return prompt.String()
}

func TestInsightPromptWithoutTrackersSaysNoneWereShared(t *testing.T) {
	prompt := renderInsightPrompt(t, "")
	if !strings.Contains(prompt, "has not shared habit trackers") {
		t.Error("the prompt does not say that no tracker was shared")
	}
	if strings.Contains(prompt, "<habit_trackers>") {
		t.Error("the prompt carries a tracker block that was not given")
	}
}

func TestInsightPromptTrackersAreBackgroundWithCompanionRules(t *testing.T) {
	prompt := renderInsightPrompt(t, `<tracker habit="alcohol" aim="wants to stop">`)
	required := []string{
		"<habit_trackers>",
		`<tracker habit="alcohol"`,
		"They are not evidence",
		"tracker has no source id",
		"as of today (2026-12-09), not the period",
		"never say that something counted there happened during the period",
		"must not have any number of days",
		"in their tracker notes",
		"`observation` states what the sources contain, so it never mentions a",
		"no tapering schedules",
		"must not turn into such a plan",
		"never \"slip\" or \"relapse\"",
		"Do not praise, rank, or score streaks",
		"Today: 2026-12-09",
	}
	for _, want := range required {
		if !strings.Contains(prompt, want) {
			t.Errorf("insight prompt with trackers is missing %q", want)
		}
	}
	// Evidence stays limited to the three source types.
	if !strings.Contains(prompt, "`source_type` is `journal`, `message`, or `memory`") {
		t.Error("the prompt no longer limits evidence to journal, message and memory")
	}
}

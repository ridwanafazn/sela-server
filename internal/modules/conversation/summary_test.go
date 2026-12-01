package conversation

import (
	"strings"
	"testing"
	"time"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
)

func TestBuildConversationContextIncludesSummaryAndRecalledMessages(t *testing.T) {
	contextText := BuildConversationContext(
		"The user is deciding whether to change jobs.",
		[]Message{
			{ID: "m2", Role: RoleAssistant, Content: "You mentioned a deadline.", CreatedAt: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)},
			{ID: "m1", Role: RoleUser, Content: "I feel stuck <at work>.", CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
		},
	)
	for _, want := range []string{
		"<conversation_summary>",
		"deciding whether to change jobs",
		`<conversation_message role="user">`,
		"I feel stuck &lt;at work&gt;.",
		`<conversation_message role="assistant">`,
	} {
		if !strings.Contains(contextText, want) {
			t.Errorf("context is missing %q: %s", want, contextText)
		}
	}
	if strings.Index(contextText, "I feel stuck") > strings.Index(contextText, "You mentioned a deadline") {
		t.Error("recalled messages are not in chronological order")
	}
}

func TestBuildConversationContextEmpty(t *testing.T) {
	if got := BuildConversationContext("", nil); got != "" {
		t.Errorf("empty context = %q", got)
	}
}

var _ ai.LLMProvider = (*ai.FakeLLM)(nil)

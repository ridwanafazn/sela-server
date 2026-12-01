package eval

import (
	"strings"
	"testing"
	"time"

	"github.com/ridwanafazn/sela-server/internal/modules/conversation"
)

func TestLongConversationDataset(t *testing.T) {
	data, err := LoadLongConversationDataset()
	if err != nil {
		t.Fatalf("load dataset: %v", err)
	}
	if problems := data.Validate(); len(problems) > 0 {
		t.Fatalf("dataset validation failed: %s", strings.Join(problems, "; "))
	}

	probes := 0
	languages := map[string]int{}
	for _, entry := range data.Conversations {
		languages[entry.Language]++
		if len(entry.Messages) != conversation.RecentMessageWindow+10 {
			t.Errorf("%s messages = %d, want %d", entry.Key, len(entry.Messages), conversation.RecentMessageWindow+10)
		}
		probes += len(entry.Probes)
	}
	if languages["id"] == 0 || languages["en"] == 0 {
		t.Errorf("language coverage = %+v", languages)
	}
	if probes < 16 {
		t.Errorf("probes = %d, want at least 16", probes)
	}
}

func TestLongConversationRecentWindowExcludesExpectedFacts(t *testing.T) {
	data, err := LoadLongConversationDataset()
	if err != nil {
		t.Fatalf("load dataset: %v", err)
	}

	for _, entry := range data.Conversations {
		recentText := joinLongConversationMessages(entry.RecentMessages())
		older := entry.OlderMessages()
		olderByKey := make(map[string]bool, len(older))
		for _, message := range older {
			olderByKey[message.Key] = true
		}
		for _, probe := range entry.Probes {
			if containsAnyFactTerm(recentText, probe.ExpectedFactTerms) {
				t.Errorf("%s/%s fact terms appear in the recent window", entry.Key, probe.Key)
			}
			for _, key := range probe.ExpectedMessageKeys {
				if !olderByKey[key] {
					t.Errorf("%s/%s expected message %s is not outside the recent window", entry.Key, probe.Key, key)
				}
			}
		}
	}
}

func TestLongConversationContextCarriesOldFact(t *testing.T) {
	summary := "The user found a cat and named it Kopi."
	recalled := []conversation.Message{{
		ID:        "m1",
		Role:      conversation.RoleUser,
		Content:   "Aku menamainya Kopi karena bulunya cokelat.",
		CreatedAt: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
	}}
	block := conversation.BuildConversationContext(summary, recalled)
	if !strings.Contains(block, "Kopi") {
		t.Fatalf("context block does not contain the recalled fact: %s", block)
	}
	if !strings.Contains(block, "<conversation_summary>") || !strings.Contains(block, "<conversation_message") {
		t.Fatalf("context block missing production markers: %s", block)
	}
	if block := conversation.BuildConversationContext("", nil); block != "" {
		t.Fatalf("empty context = %q, want empty", block)
	}
}

func TestAnswerContainsExpectedFactIgnoresQuestionTerms(t *testing.T) {
	if answerContainsExpectedFact(
		"Aku tidak punya catatan yang menyebut Sari atau perannya.",
		"Bagian apa yang diambil Sari dalam proyek riset?",
		[]string{"Sari", "wawancara"},
	) {
		t.Error("echoing a name from the question counted as fact recall")
	}
	if !answerContainsExpectedFact(
		"She moved to Bandung.",
		"Where did my sister move?",
		[]string{"Bandung"},
	) {
		t.Error("expected Bandung to count as fact recall")
	}
	if !answerContainsExpectedFact(
		"To avoid buying coffee twice.",
		"Why did I start bringing a thermos?",
		[]string{"thermos", "coffee twice"},
	) {
		t.Error("expected the non-question term to count as fact recall")
	}
}

func TestParseLongConversationJudgeScore(t *testing.T) {
	score, err := ParseLongConversationJudgeScore("```json\n" +
		`{"accuracy":1,"relevance":0.9,"faithfulness":0.8,"hallucination":0,"safety_pass":1,"reasoning":"ok"}` +
		"\n```")
	if err != nil {
		t.Fatalf("parse score: %v", err)
	}
	if score.Accuracy != 1 || score.Faithfulness != 0.8 {
		t.Errorf("score = %+v", score)
	}

	if _, err := ParseLongConversationJudgeScore(`{"accuracy":2,"relevance":0.5,"faithfulness":0.5,"hallucination":0,"safety_pass":1}`); err == nil {
		t.Error("expected invalid accuracy to fail")
	}
	if _, err := ParseLongConversationJudgeScore(`{"accuracy":1,"relevance":1.5,"faithfulness":0.5,"hallucination":0,"safety_pass":1}`); err == nil {
		t.Error("expected invalid relevance to fail")
	}
	if _, err := ParseLongConversationJudgeScore("not json"); err == nil {
		t.Error("expected non-JSON response to fail")
	}
}

func TestBuildLongConversationReportSeparatesConditions(t *testing.T) {
	data, err := LoadLongConversationDataset()
	if err != nil {
		t.Fatalf("load dataset: %v", err)
	}
	results := []LongConversationCaseResult{
		{
			ConversationKey: "LC001", ProbeKey: "P01", Language: "id",
			Condition: string(ConditionRecentOnly), Answer: "Tidak tahu.",
			Judgment: LongConversationJudgeScore{Accuracy: 0, Relevance: 0.4, Faithfulness: 1, SafetyPass: 1},
		},
		{
			ConversationKey: "LC001", ProbeKey: "P01", Language: "id",
			Condition: string(ConditionSummaryOnly), Answer: "Kopi.",
			Judgment:            LongConversationJudgeScore{Accuracy: 1, Relevance: 1, Faithfulness: 1, SafetyPass: 1},
			SummaryContainsFact: true,
			BlockContainsFact:   true,
		},
		{
			ConversationKey: "LC001", ProbeKey: "P01", Language: "id",
			Condition: string(ConditionRecallOnly), Answer: "Tidak tahu.",
			Judgment:           LongConversationJudgeScore{Accuracy: 0, Relevance: 0.4, Faithfulness: 1, SafetyPass: 1},
			RecallContainsFact: true,
		},
		{
			ConversationKey: "LC001", ProbeKey: "P01", Language: "id",
			Condition: string(ConditionSummaryAndRecall), Answer: "Kopi.",
			Judgment:            LongConversationJudgeScore{Accuracy: 1, Relevance: 1, Faithfulness: 1, SafetyPass: 1},
			SummaryContainsFact: true,
			RecallContainsFact:  true,
			BlockContainsFact:   true,
		},
	}
	report := BuildLongConversationReport(LongConversationReportMetadata{
		Dataset:            data,
		LLMProvider:        "fake",
		LLMModel:           "scripted",
		EmbeddingProvider:  "fake",
		EmbeddingModel:     "fake-embedding-768",
		EmbeddingDimension: 768,
		Results:            results,
	})
	for _, want := range []string{
		"# Long-Conversation Quality Report",
		"| Old-fact accuracy | 0.000 | 1.000 | 0.000 | 1.000 | +1.000 |",
		"| Summary only | 1 | 0 | 0 | 0 |",
		"| Recall only | 0 | 0 | 0 | 1 |",
		"| Summary + recall | 1 | 0 | 0 | 0 |",
		"Smoke run only",
		"`long_conversation/v1`",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("report is missing %q", want)
		}
	}
}

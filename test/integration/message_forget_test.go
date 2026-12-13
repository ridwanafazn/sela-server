//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/conversation"
	"github.com/ridwanafazn/sela-server/internal/modules/insight"
	"github.com/ridwanafazn/sela-server/internal/platform/database"
)

// recordingLLM keeps what it was asked; during runs while the reply is being made.
type recordingLLM struct {
	last   ai.GenerateRequest
	calls  int
	broken bool
	during func()
}

func (r *recordingLLM) Generate(_ context.Context, request ai.GenerateRequest) (*ai.GenerateResponse, error) {
	r.calls++
	r.last = request
	if r.during != nil {
		r.during()
	}
	if r.broken {
		return nil, ai.ErrUnavailable
	}
	return &ai.GenerateResponse{Content: fmt.Sprintf("Jawaban %d.", r.calls), Model: "fake-chat", FinishReason: "stop"}, nil
}

func (r *recordingLLM) asked() string {
	var out strings.Builder
	out.WriteString(r.last.System)
	for _, message := range r.last.Messages {
		out.WriteString("\n" + message.Content)
	}
	return out.String()
}

type forgetFixture struct {
	db      *database.DB
	service *conversation.Service
	llm     *recordingLLM
	user    string
	conv    string
}

func (f forgetFixture) send(t *testing.T, key, text string, replaceFrom ...string) *conversation.SendPayload {
	t.Helper()
	payload, err := f.service.SendMessage(context.Background(), f.user, f.conv, key, text, replaceFrom...)
	if err != nil {
		t.Fatalf("send %q: %v", text, err)
	}
	return payload
}

func (f forgetFixture) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if err := f.db.Gorm.Exec(query, args...).Error; err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

func (f forgetFixture) text(t *testing.T, query string, args ...any) string {
	t.Helper()
	var value string
	if err := f.db.Gorm.Raw(query, args...).Row().Scan(&value); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	return value
}

func (f forgetFixture) history(t *testing.T) string {
	t.Helper()
	return f.text(t, `SELECT COALESCE(string_agg(content, ' | ' ORDER BY created_at, id), '') FROM messages WHERE conversation_id = ?`, f.conv)
}

// derive stores what the workers would have made from one message: a summary up
// to it, a memory, and an insight that cites it.
func (f forgetFixture) derive(t *testing.T, messageID, marker string, confirmed bool) (memoryID, insightID string) {
	t.Helper()
	memoryID, insightID = uuid.NewString(), uuid.NewString()
	f.exec(t, `INSERT INTO conversation_summaries
		(id, conversation_id, user_id, summary, through_message_id, through_created_at, message_count, prompt_version, model)
		SELECT ?, conversation_id, user_id, ?, id, created_at, 2, 'v1', 'fake' FROM messages WHERE id = ?`,
		uuid.NewString(), "Ringkasan "+marker, messageID)
	f.exec(t, `INSERT INTO personal_memories (id, user_id, content, status, confidence, source_count, last_confirmed_at)
		VALUES (?, ?, ?, 'active', 0.9, 1, CASE WHEN ? THEN now() END)`,
		memoryID, f.user, "Memori "+marker, confirmed)
	f.exec(t, `INSERT INTO memory_sources (id, memory_id, message_id) VALUES (?, ?, ?)`, uuid.NewString(), memoryID, messageID)
	f.exec(t, `INSERT INTO insights (id, user_id, title, summary, observation, interpretation, confidence,
		confidence_label, reflection_question, suggested_direction, generation_type)
		VALUES (?, ?, ?, 'r', 'o', 'i', 0.5, 'limited', 'q', 'accept', 'on_demand')`,
		insightID, f.user, "Insight "+marker)
	f.exec(t, `INSERT INTO insight_evidence (id, insight_id, message_id, note) VALUES (?, ?, ?, ?)`,
		uuid.NewString(), insightID, messageID, "Catatan "+marker)
	return memoryID, insightID
}

// gone checks that nothing derived from a deleted message still carries it.
func (f forgetFixture) gone(t *testing.T, insightID, marker string) {
	t.Helper()
	if got := f.text(t, `SELECT count(*)::text FROM conversation_summaries WHERE summary = ?`, "Ringkasan "+marker); got != "0" {
		t.Errorf("summaries of %s = %s, want 0", marker, got)
	}
	earlier, err := insight.NewRepository(f.db.Gorm).EarlierInsights(context.Background(), f.user, 5)
	if err != nil {
		t.Fatalf("earlier insights: %v", err)
	}
	for _, record := range earlier {
		if record.Title == "Insight "+marker {
			t.Errorf("insight %s is still fed to the next one", marker)
		}
	}
	evidence, err := insight.NewRepository(f.db.Gorm).Evidence(context.Background(), insightID)
	if err != nil {
		t.Fatalf("evidence: %v", err)
	}
	if len(evidence) != 1 || !evidence[0].SourceDeleted || evidence[0].SourceType != "message" ||
		strings.Contains(evidence[0].Note, marker) {
		t.Errorf("evidence of %s = %+v", marker, evidence)
	}
}

func TestCompanionMessagesCanBeReplacedAndDeleted(t *testing.T) {
	router, db := newAPI(t, testConfig())
	ctx := context.Background()
	account := newTestUser(t, router)
	llm := &recordingLLM{}
	service := conversation.NewService(
		conversation.NewRepository(db.Gorm),
		nil, nil, nil, nil, nil,
		"fake", llm, nil, conversation.Limits{}, "fake-chat",
		testLogger(),
	).WithPrivacy(failingContextPrivacy{})
	conv := mustCreateConversation(t, router, account.AccessToken, "Hapus")
	f := forgetFixture{db: db, service: service, llm: llm, user: account.User.ID, conv: conv.ID}

	first := f.send(t, uuid.NewString(), "Pesan satu.")
	secondKey := uuid.NewString()
	second := f.send(t, secondKey, "Pesan dua.")
	f.send(t, uuid.NewString(), "Pesan tiga.")
	memoryID, insightID := f.derive(t, second.UserMessage.ID, "dua", false)
	before := f.history(t)

	// While a replacement is answered, memories only it supports are left out;
	// one that something else also supports is kept.
	shared := uuid.NewString()
	f.exec(t, `INSERT INTO personal_memories (id, user_id, content, status, source_count) VALUES (?, ?, 'Memori bersama', 'active', 2)`, shared, f.user)
	for _, id := range []string{second.UserMessage.ID, first.UserMessage.ID} {
		f.exec(t, `INSERT INTO memory_sources (id, memory_id, message_id) VALUES (?, ?, ?)`, uuid.NewString(), shared, id)
	}
	left, err := conversation.NewRepository(db.Gorm).MemoriesOnlyFrom(
		ctx, f.conv, second.UserMessage.CreatedAt, second.UserMessage.ID, []string{memoryID, shared})
	if err != nil || !left[memoryID] || left[shared] {
		t.Fatalf("memories only from the replaced messages = %v, %v", left, err)
	}

	// A replacement that gets no reply changes nothing.
	llm.broken = true
	if _, err := service.SendMessage(ctx, f.user, f.conv, uuid.NewString(), "Pesan dua baru.", second.UserMessage.ID); err == nil {
		t.Fatal("a failed send returned a reply")
	}
	if got := f.history(t); got != before {
		t.Fatalf("history after a failed replacement = %q, want %q", got, before)
	}
	llm.broken = false

	// Only the person's own message in this conversation can be replaced.
	for _, id := range []string{uuid.NewString(), second.AssistantMessage.ID} {
		if _, err := service.SendMessage(ctx, f.user, f.conv, uuid.NewString(), "Lain.", id); err == nil {
			t.Fatalf("replaced %s", id)
		}
	}

	replaceKey := uuid.NewString()
	replaced := f.send(t, replaceKey, "Pesan dua baru.", second.UserMessage.ID)
	asked := llm.asked()
	for _, old := range []string{"Pesan dua.", "Pesan tiga.", "Ringkasan dua"} {
		if strings.Contains(asked, old) {
			t.Errorf("the model still read %q", old)
		}
	}
	want := "Pesan satu. | " + first.AssistantMessage.Content + " | Pesan dua baru. | " + replaced.AssistantMessage.Content
	if got := f.history(t); got != want {
		t.Fatalf("history after a replacement = %q, want %q", got, want)
	}
	f.gone(t, insightID, "dua")
	if got := f.text(t, `SELECT status FROM personal_memories WHERE content = 'Memori dua'`); got != "deleted" {
		t.Errorf("unconfirmed memory = %s, want deleted", got)
	}
	if got := f.text(t, `SELECT count(*)::text FROM idempotency_keys WHERE key = ?`, secondKey); got != "0" {
		t.Errorf("stored reply of the replaced message = %s, want 0", got)
	}

	// Sending the same replacement again gets the stored reply.
	again := f.send(t, replaceKey, "Pesan dua baru.", second.UserMessage.ID)
	if again.AssistantMessage.ID != replaced.AssistantMessage.ID {
		t.Error("a retried replacement made a second reply")
	}

	// Deleting a reply takes its question with it, and leaves the rest.
	third := f.send(t, uuid.NewString(), "Pesan empat.")
	_, confirmedInsight := f.derive(t, replaced.UserMessage.ID, "baru", true)
	stranger := newTestUser(t, router)
	path := "/api/v1/messages/" + replaced.AssistantMessage.ID
	if got := do(t, router, http.MethodDelete, path, requestOptions{token: stranger.AccessToken}); got.Status != http.StatusNotFound {
		t.Fatalf("delete by a stranger = %d, want 404", got.Status)
	}
	if got := do(t, router, http.MethodDelete, path, requestOptions{token: account.AccessToken}); got.Status != http.StatusNoContent {
		t.Fatalf("delete = %d: %s", got.Status, got.Body)
	}
	want = "Pesan satu. | " + first.AssistantMessage.Content + " | Pesan empat. | " + third.AssistantMessage.Content
	if got := f.history(t); got != want {
		t.Fatalf("history after a delete = %q, want %q", got, want)
	}
	f.gone(t, confirmedInsight, "baru")
	// The person confirmed this one, so it waits for their review.
	if got := f.text(t, `SELECT status FROM personal_memories WHERE content = 'Memori baru'`); got != "candidate" {
		t.Errorf("confirmed memory = %s, want candidate", got)
	}
	if got := do(t, router, http.MethodDelete, path, requestOptions{token: account.AccessToken}); got.Status != http.StatusNotFound {
		t.Errorf("second delete = %d, want 404", got.Status)
	}

	// A message deleted while its reply is being made gets none.
	llm.during = func() {

		id := f.text(t, `SELECT id::text FROM messages WHERE content = 'Pesan lima.'`)
		if err := service.DeleteMessage(ctx, f.user, id); err != nil {
			t.Errorf("delete during send: %v", err)
		}
	}
	if _, err := service.SendMessage(ctx, f.user, f.conv, uuid.NewString(), "Pesan lima."); err == nil {
		t.Fatal("a withdrawn message got a reply")
	}
	if got := f.history(t); got != want {
		t.Fatalf("history after a withdrawn send = %q, want %q", got, want)
	}
}

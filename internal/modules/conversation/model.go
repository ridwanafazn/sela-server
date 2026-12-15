package conversation

import (
	"encoding/json"
	"time"
)

// Message roles.
const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
)

// Conversation is a Companion session.
type Conversation struct {
	ID        string     `gorm:"column:id;primaryKey;type:uuid"`
	UserID    string     `gorm:"column:user_id;type:uuid"`
	Title     *string    `gorm:"column:title"`
	CreatedAt time.Time  `gorm:"column:created_at"`
	UpdatedAt time.Time  `gorm:"column:updated_at"`
	DeletedAt *time.Time `gorm:"column:deleted_at"`
	// Preview is read by the list only.
	Preview *string `gorm:"column:preview;->"`
}

// TableName pins the table name.
func (Conversation) TableName() string {
	return "conversations"
}

// Message is one conversation turn.
type Message struct {
	ID             string    `gorm:"column:id;primaryKey;type:uuid"`
	ConversationID string    `gorm:"column:conversation_id;type:uuid"`
	UserID         string    `gorm:"column:user_id;type:uuid"`
	Role           string    `gorm:"column:role"`
	Content        string    `gorm:"column:content"`
	IdempotencyKey *string   `gorm:"column:idempotency_key;type:uuid"`
	Metadata       []byte    `gorm:"column:metadata"`
	CreatedAt      time.Time `gorm:"column:created_at"`
}

// TableName pins the table name.
func (Message) TableName() string {
	return "messages"
}

// IdempotencyRecord is a stored replayable response.
type IdempotencyRecord struct {
	ID             string    `gorm:"column:id;primaryKey;type:uuid"`
	UserID         string    `gorm:"column:user_id;type:uuid"`
	Key            string    `gorm:"column:key"`
	Endpoint       string    `gorm:"column:endpoint"`
	RequestHash    string    `gorm:"column:request_hash"`
	ResponseStatus *int      `gorm:"column:response_status"`
	ResponseBody   []byte    `gorm:"column:response_body"`
	JobID          *string   `gorm:"column:job_id;type:uuid"`
	ExpiresAt      time.Time `gorm:"column:expires_at"`
	CreatedAt      time.Time `gorm:"column:created_at"`
}

// TableName pins the table name.
func (IdempotencyRecord) TableName() string {
	return "idempotency_keys"
}

// ConversationSummary is one rolling summary version for a conversation.
type ConversationSummary struct {
	ID               string    `gorm:"column:id;primaryKey;type:uuid"`
	ConversationID   string    `gorm:"column:conversation_id;type:uuid"`
	UserID           string    `gorm:"column:user_id;type:uuid"`
	Summary          string    `gorm:"column:summary"`
	ThroughMessageID string    `gorm:"column:through_message_id;type:uuid"`
	ThroughCreatedAt time.Time `gorm:"column:through_created_at"`
	MessageCount     int       `gorm:"column:message_count"`
	PromptVersion    string    `gorm:"column:prompt_version"`
	Model            string    `gorm:"column:model"`
	CreatedAt        time.Time `gorm:"column:created_at"`
}

// TableName pins the table name.
func (ConversationSummary) TableName() string {
	return "conversation_summaries"
}

// MessageEmbedding is a stored vector for a conversation message.
type MessageEmbedding struct {
	ID             string    `gorm:"column:id;primaryKey;type:uuid"`
	UserID         string    `gorm:"column:user_id;type:uuid"`
	ConversationID string    `gorm:"column:conversation_id;type:uuid"`
	MessageID      string    `gorm:"column:message_id;type:uuid"`
	EmbeddingModel string    `gorm:"column:embedding_model"`
	ContentHash    string    `gorm:"column:content_hash"`
	Embedding      string    `gorm:"column:embedding"`
	CreatedAt      time.Time `gorm:"column:created_at"`
}

// TableName pins the table name.
func (MessageEmbedding) TableName() string {
	return "message_embeddings"
}

// MessageFeedback is an append-only user assessment of one assistant message.
type MessageFeedback struct {
	ID            string    `gorm:"column:id;primaryKey;type:uuid"`
	MessageID     string    `gorm:"column:message_id;type:uuid"`
	UserID        string    `gorm:"column:user_id;type:uuid"`
	Helpful       bool      `gorm:"column:helpful"`
	SourceCorrect *bool     `gorm:"column:source_correct"`
	CreatedAt     time.Time `gorm:"column:created_at"`
}

// TableName pins the table name.
func (MessageFeedback) TableName() string {
	return "message_feedback"
}

// MessageFeedbackView is the API representation of feedback.
type MessageFeedbackView struct {
	ID            string    `json:"id"`
	MessageID     string    `json:"message_id"`
	Helpful       bool      `json:"helpful"`
	SourceCorrect *bool     `json:"source_correct"`
	CreatedAt     time.Time `json:"created_at"`
}

// ConversationView is the API representation of a conversation.
type ConversationView struct {
	ID        string    `json:"id"`
	Title     *string   `json:"title"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	// Preview is the start of the person's first message, on the list only.
	Preview *string `json:"preview,omitempty"`
}

// SourceView is the API representation of one Companion source. Only journal
// metadata and a bounded excerpt are exposed; retrieval scores and internal
// ranking data stay private.
type SourceView struct {
	JournalID string  `json:"journal_id"`
	Date      string  `json:"date"`
	Title     *string `json:"title"`
	Snippet   string  `json:"snippet"`
}

// MessageView is the API representation of a message.
type MessageView struct {
	ID        string       `json:"id"`
	Role      string       `json:"role"`
	Content   string       `json:"content"`
	CreatedAt time.Time    `json:"created_at"`
	Sources   []SourceView `json:"sources,omitempty"`
	// References is published material found for the reply.
	References []ReferenceView `json:"references,omitempty"`
}

// SendPayload is the response for a Companion message exchange.
type SendPayload struct {
	UserMessage      MessageView `json:"user_message"`
	AssistantMessage MessageView `json:"assistant_message"`
}

// ConversationPage is a page of conversations.
type ConversationPage struct {
	Items      []ConversationView
	NextCursor *string
	HasMore    bool
}

// MessagePage is a page of messages.
type MessagePage struct {
	Items      []MessageView
	NextCursor *string
	HasMore    bool
}

func newConversationView(conversation *Conversation) ConversationView {
	return ConversationView{
		ID:        conversation.ID,
		Title:     conversation.Title,
		CreatedAt: conversation.CreatedAt,
		UpdatedAt: conversation.UpdatedAt,
		Preview:   conversation.Preview,
	}
}

func messageSources(metadata []byte) []SourceView {
	if len(metadata) == 0 {
		return nil
	}
	var parsed struct {
		Sources []SourceView `json:"sources"`
	}
	if err := json.Unmarshal(metadata, &parsed); err != nil {
		return nil
	}
	return parsed.Sources
}

func messageReferences(metadata []byte) []ReferenceView {
	var parsed struct {
		References []ReferenceView `json:"references"`
	}
	if len(metadata) == 0 || json.Unmarshal(metadata, &parsed) != nil {
		return nil
	}
	return parsed.References
}

func newMessageView(message *Message) MessageView {
	return MessageView{
		ID:         message.ID,
		Role:       message.Role,
		Content:    message.Content,
		CreatedAt:  message.CreatedAt,
		Sources:    messageSources(message.Metadata),
		References: messageReferences(message.Metadata),
	}
}

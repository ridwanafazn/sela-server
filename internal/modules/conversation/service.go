package conversation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/journal"
	"github.com/ridwanafazn/sela-server/internal/modules/memory"
	"github.com/ridwanafazn/sela-server/internal/modules/privacy"
	"github.com/ridwanafazn/sela-server/internal/platform/aiusage"
	"github.com/ridwanafazn/sela-server/internal/platform/observability"
	"github.com/ridwanafazn/sela-server/internal/platform/ratelimit"
	"github.com/ridwanafazn/sela-server/internal/platform/reference"
	"github.com/ridwanafazn/sela-server/internal/platform/safety"
	"github.com/ridwanafazn/sela-server/internal/shared/apierrors"
	"github.com/ridwanafazn/sela-server/internal/shared/ids"
	"github.com/ridwanafazn/sela-server/internal/shared/pgvector"
	"github.com/ridwanafazn/sela-server/internal/shared/queryunderstanding"
	"github.com/ridwanafazn/sela-server/internal/shared/requestid"
	"github.com/ridwanafazn/sela-server/prompts"
)

const (
	idempotencyTTL        = 24 * time.Hour
	pendingIdempotencyAge = 2 * time.Minute
	historyTokenBudget    = 4000
	// Reasoning-capable models spend tokens on hidden reasoning before the
	// visible answer, so the output budget must cover both, with room for a
	// long answer. A reply that still reaches it is handled by completeReply.
	maxOutputTokens          = 6000
	conversationPageLimit    = 100
	defaultPageLimit         = 20
	companionRateLimitKey    = "companion.message"
	maxCompanionSources      = 5
	maxCompanionSnippetRunes = 240
)

// Limits holds Companion rate limits.
type Limits struct {
	CompanionPerMinute int
}

// Service implements conversation persistence and the Companion pipeline.
type Service struct {
	repo      *Repository
	retrieval *journal.RetrievalService
	memories  MemoryRetriever
	jobs      JobEnqueuer
	safety    *safety.Service
	// classifier is nil unless the second safety layer is enabled.
	classifier *SafetyClassifier
	// references is nil unless reference search is enabled.
	references reference.Finder
	usage      *aiusage.Service
	privacy    PrivacyReader
	trackers   TrackerReader
	provider   string
	llm        ai.LLMProvider
	limiter    *ratelimit.Limiter
	limits     Limits
	model      string

	messageEmbeddings         ai.EmbeddingProvider
	messageEmbeddingModel     string
	messageEmbeddingDimension int

	metrics *observability.Registry
	log     *slog.Logger
	now     func() time.Time
}

// MemoryRetriever returns confirmed and candidate memories relevant to a
// message.
type MemoryRetriever interface {
	Retrieve(ctx context.Context, userID, query string, limit int) ([]memory.RetrievedMemory, error)
}

// JobEnqueuer schedules derived work in the same transaction as a message.
type JobEnqueuer interface {
	EnqueueMessageMemoryExtraction(ctx context.Context, tx *gorm.DB, userID, messageID, contentHash string, runAt time.Time) error
	EnqueueMessageEmbedding(ctx context.Context, tx *gorm.DB, userID, conversationID, messageID, contentHash, model string, runAt time.Time) error
	EnqueueConversationSummary(ctx context.Context, tx *gorm.DB, userID, conversationID, messageID string, runAt time.Time) error
}

// PrivacyReader reports which personal context categories are allowed.
type PrivacyReader interface {
	AIContextMode(ctx context.Context, userID string) (string, error)
}

// TrackerReader returns the block of habit tracker facts the user allowed the
// Companion to read, or "" when they did not.
type TrackerReader interface {
	CompanionContext(ctx context.Context, userID string) (string, error)
}

// NewService creates the Companion service.
func NewService(
	repo *Repository,
	retrieval *journal.RetrievalService,
	memories MemoryRetriever,
	jobs JobEnqueuer,
	safetyService *safety.Service,
	usage *aiusage.Service,
	provider string,
	llm ai.LLMProvider,
	limiter *ratelimit.Limiter,
	limits Limits,
	model string,
	log *slog.Logger,
) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{
		repo:      repo,
		retrieval: retrieval,
		memories:  memories,
		jobs:      jobs,
		safety:    safetyService,
		usage:     usage,
		provider:  provider,
		llm:       llm,
		limiter:   limiter,
		limits:    limits,
		model:     model,
		log:       log,
		now:       time.Now,
	}
}

// WithTrackers lets the Companion read habit trackers the user allowed. Without
// it, it never does.
func (s *Service) WithTrackers(reader TrackerReader) *Service {
	s.trackers = reader
	return s
}

// WithPrivacy configures personal-context enforcement.
func (s *Service) WithPrivacy(reader PrivacyReader) *Service {
	s.privacy = reader
	return s
}

// WithMessageEmbeddings enables semantic recall of older conversation
// messages for long conversations.
func (s *Service) WithMessageEmbeddings(provider ai.EmbeddingProvider, model string, dimension int) *Service {
	if dimension <= 0 {
		dimension = 768
	}
	s.messageEmbeddings = provider
	s.messageEmbeddingModel = model
	s.messageEmbeddingDimension = dimension
	return s
}

// WithMetrics enables Companion generation metrics.
func (s *Service) WithMetrics(registry *observability.Registry) *Service {
	s.metrics = registry
	return s
}

// CreateConversation creates a Companion session.
func (s *Service) CreateConversation(ctx context.Context, userID string, title *string) (*ConversationView, error) {
	if title != nil && utf8.RuneCountInString(*title) > 200 {
		return nil, apierrors.Validation("The request is invalid.", apierrors.Detail{
			Field:   "title",
			Code:    "TOO_LONG",
			Message: "Title must be at most 200 characters.",
		})
	}

	id, err := ids.New()
	if err != nil {
		return nil, err
	}
	now := s.now().UTC()

	conversation := &Conversation{
		ID:        id,
		UserID:    userID,
		Title:     title,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.repo.CreateConversation(ctx, conversation); err != nil {
		return nil, err
	}

	view := newConversationView(conversation)
	return &view, nil
}

// ListConversations returns a page of conversations.
func (s *Service) ListConversations(ctx context.Context, userID, cursor string, limit int) (*ConversationPage, error) {
	limit = clampLimit(limit)

	var (
		after   *time.Time
		afterID string
	)
	if cursor != "" {
		updatedAt, id, err := decodeConversationCursor(cursor)
		if err != nil {
			return nil, invalidCursor("cursor")
		}
		after = &updatedAt
		afterID = id
	}

	conversations, err := s.repo.ListConversations(ctx, userID, after, afterID, limit)
	if err != nil {
		return nil, err
	}

	hasMore := len(conversations) > limit
	if hasMore {
		conversations = conversations[:limit]
	}

	items := make([]ConversationView, 0, len(conversations))
	for index := range conversations {
		items = append(items, newConversationView(&conversations[index]))
	}

	var nextCursor *string
	if hasMore && len(conversations) > 0 {
		last := conversations[len(conversations)-1]
		value := encodeConversationCursor(last.UpdatedAt, last.ID)
		nextCursor = &value
	}

	return &ConversationPage{Items: items, NextCursor: nextCursor, HasMore: hasMore}, nil
}

// GetConversation returns one owned conversation.
func (s *Service) GetConversation(ctx context.Context, userID, conversationID string) (*ConversationView, error) {
	conversation, err := s.repo.GetConversation(ctx, userID, conversationID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, conversationNotFound()
	}
	if err != nil {
		return nil, err
	}
	view := newConversationView(conversation)
	return &view, nil
}

// RenameConversation updates an owned conversation title.
func (s *Service) RenameConversation(ctx context.Context, userID, conversationID, title string) (*ConversationView, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, apierrors.Validation("The request is invalid.", apierrors.Detail{
			Field:   "title",
			Code:    "REQUIRED",
			Message: "Title is required.",
		})
	}
	if utf8.RuneCountInString(title) > 200 {
		return nil, apierrors.Validation("The request is invalid.", apierrors.Detail{
			Field:   "title",
			Code:    "TOO_LONG",
			Message: "Title must be at most 200 characters.",
		})
	}

	conversation, err := s.repo.UpdateConversationTitle(ctx, userID, conversationID, title, s.now().UTC())
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, conversationNotFound()
	}
	if err != nil {
		return nil, err
	}
	view := newConversationView(conversation)
	return &view, nil
}

// DeleteConversation soft-deletes a conversation.
func (s *Service) DeleteConversation(ctx context.Context, userID, conversationID string) error {
	now := s.now().UTC()
	var deleted bool

	err := s.repo.Transaction(ctx, func(tx *gorm.DB) error {
		removed, err := s.repo.SoftDeleteConversationTx(tx, userID, conversationID, now)
		if err != nil {
			return err
		}
		if !removed {
			return nil
		}
		deleted = true
		return memory.ReconcileConversationSourcesTx(ctx, tx, userID, conversationID, now)
	})
	if err != nil {
		return err
	}
	if !deleted {
		return conversationNotFound()
	}
	return nil
}

// ListMessages returns a page of messages in ascending chronological order.
func (s *Service) ListMessages(ctx context.Context, userID, conversationID, before string, limit int) (*MessagePage, error) {
	if _, err := s.repo.GetConversation(ctx, userID, conversationID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, conversationNotFound()
		}
		return nil, err
	}

	limit = clampLimit(limit)

	var (
		beforeTime *time.Time
		beforeID   string
	)
	if before != "" {
		createdAt, id, err := decodeMessageCursor(before)
		if err != nil {
			return nil, invalidCursor("before")
		}
		beforeTime = &createdAt
		beforeID = id
	}

	messages, err := s.repo.ListMessages(ctx, conversationID, beforeTime, beforeID, limit)
	if err != nil {
		return nil, err
	}

	hasMore := len(messages) > limit
	if hasMore {
		messages = messages[:limit]
	}

	var nextCursor *string
	if hasMore && len(messages) > 0 {
		last := messages[len(messages)-1]
		value := encodeMessageCursor(last.CreatedAt, last.ID)
		nextCursor = &value
	}

	items := make([]MessageView, 0, len(messages))
	for index := len(messages) - 1; index >= 0; index-- {
		items = append(items, newMessageView(&messages[index]))
	}

	return &MessagePage{Items: items, NextCursor: nextCursor, HasMore: hasMore}, nil
}

// SendMessage persists the user message, generates a Companion response, and
// stores the assistant message. With replaceFrom, the new message takes the
// place of that one and of everything after it (edit, or ask again).
func (s *Service) SendMessage(ctx context.Context, userID, conversationID, idempotencyKey, content string, replaceFrom ...string) (*SendPayload, error) {
	if err := validateContent(content); err != nil {
		return nil, err
	}
	// A stop never drops a crisis message: the way to help must reach the history.
	if s.safety != nil && safety.Assess(content).Level == safety.LevelCrisis {
		ctx = context.WithoutCancel(ctx)
	}
	if err := s.enforceRateLimit(ctx, userID); err != nil {
		return nil, err
	}
	if _, err := s.repo.GetConversation(ctx, userID, conversationID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, conversationNotFound()
		}
		return nil, err
	}

	now := s.now().UTC()
	endpoint := sendEndpoint(conversationID)
	requestHash := hashContent(content)
	replaceID := ""
	if len(replaceFrom) > 0 && replaceFrom[0] != "" {
		replaceID = replaceFrom[0]
		requestHash = hashContent(replaceID + "\n" + content)
	}

	recordID, err := ids.New()
	if err != nil {
		return nil, err
	}
	messageID, err := ids.New()
	if err != nil {
		return nil, err
	}

	userMessage := &Message{
		ID:             messageID,
		ConversationID: conversationID,
		UserID:         userID,
		Role:           RoleUser,
		Content:        content,
		IdempotencyKey: &idempotencyKey,
		CreatedAt:      now,
	}

	record := &IdempotencyRecord{
		ID:          recordID,
		UserID:      userID,
		Key:         idempotencyKey,
		Endpoint:    endpoint,
		RequestHash: requestHash,
		ExpiresAt:   now.Add(idempotencyTTL),
		CreatedAt:   now,
	}

	var (
		replay        *SendPayload
		persistedUser *Message
		wroteMessage  bool
		replaced      *messageBoundary
	)
	err = s.repo.Transaction(ctx, func(tx *gorm.DB) error {
		claimed, err := s.repo.ClaimIdempotency(tx, record)
		if err != nil {
			return err
		}

		if !claimed {
			existing, err := s.repo.IdempotencyRecord(tx, userID, endpoint, idempotencyKey)
			if err != nil {
				return err
			}
			if existing.RequestHash != requestHash {
				return apierrors.IdempotencyKeyReused()
			}
			if !existing.ExpiresAt.After(now) {
				return apierrors.Conflict("The idempotency key has expired. Use a new key.")
			}
			if existing.ResponseStatus != nil && len(existing.ResponseBody) > 0 {
				var stored SendPayload
				if err := json.Unmarshal(existing.ResponseBody, &stored); err != nil {
					return err
				}
				replay = &stored
				return nil
			}
			if existing.CreatedAt.After(now.Add(-pendingIdempotencyAge)) {
				return apierrors.Conflict("The message is still being processed.")
			}
			if err := s.repo.DeleteIdempotencyTx(tx, existing.ID); err != nil {
				return err
			}
			claimed, err = s.repo.ClaimIdempotency(tx, record)
			if err != nil {
				return err
			}
			if !claimed {
				return apierrors.Conflict("The message is still being processed.")
			}
		}

		if replaceID != "" {
			if replaced, err = replacedFrom(tx, userID, conversationID, replaceID); err != nil {
				return err
			}
		}

		inserted, err := s.repo.CreateMessageTx(tx, userMessage)
		if err != nil {
			return err
		}
		if inserted {
			persistedUser, wroteMessage = userMessage, true
			return nil
		}

		existingMessage, err := s.repo.FindMessageByIdempotencyKey(tx, conversationID, idempotencyKey)
		if err != nil {
			return err
		}
		if existingMessage.Content != content {
			return apierrors.IdempotencyKeyReused()
		}
		persistedUser = existingMessage
		return nil
	})
	if err != nil {
		return nil, err
	}
	if replay != nil {
		return replay, nil
	}
	if persistedUser == nil {
		return nil, apierrors.Internal()
	}

	// A send that ends without a reply, because it failed or the client stopped
	// it, leaves nothing behind: the app puts the text back to be sent again.
	answered := false
	defer func() {
		if answered {
			return
		}
		written := ""
		if wroteMessage {
			written = persistedUser.ID
		}
		s.abandonSend(ctx, conversationID, record.ID, written)
	}()

	recent, err := s.recentContext(ctx, persistedUser, replaced)
	if err != nil {
		return nil, err
	}

	language, style, timezone, err := s.repo.ProfilePreferences(ctx, userID)
	if err != nil {
		return nil, err
	}

	assessment := safety.Assessment{Level: safety.LevelNone}
	if s.safety != nil {
		assessment = safety.Assess(content)
	}
	if assessment.Level == safety.LevelCrisis {
		payload, err := s.sendSafetyResponse(ctx, userID, conversationID, record, persistedUser, replaced, language, timezone, assessment)
		answered = err == nil
		return payload, err
	}

	safetyNote := ""
	if assessment.Level == safety.LevelElevated {
		safetyNote = s.safety.ElevatedInstruction(language, timezone, assessment.Category)
	}

	if s.usage != nil {
		exhausted, err := s.usage.Exhausted(ctx, userID)
		if err != nil {
			s.log.WarnContext(ctx, "ai budget check failed",
				slog.String("conversation_id", conversationID),
				slog.String("error", err.Error()),
			)
		} else if exhausted {
			s.log.WarnContext(ctx, "companion blocked by ai budget",
				slog.String("conversation_id", conversationID),
				slog.String("user_id", userID),
			)
			return nil, apierrors.RateLimited(24 * time.Hour)
		}
	}

	allowJournals, allowMemories := privacy.ContextPolicy(privacy.ContextJournalsAndMemories)
	if s.privacy != nil {
		mode, err := s.privacy.AIContextMode(ctx, userID)
		if err != nil {
			s.log.WarnContext(ctx, "companion privacy preference lookup failed; failing closed",
				slog.String("conversation_id", conversationID),
				slog.String("error", err.Error()),
			)
			allowJournals, allowMemories = privacy.ContextPolicy(privacy.ContextNone)
		} else {
			allowJournals, allowMemories = privacy.ContextPolicy(mode)
		}
	}

	// The second safety layer runs beside retrieval, only for messages the
	// phrase filter let through.
	var secondOpinion chan *safety.Assessment
	if s.classifier != nil && s.safety != nil && assessment.Level == safety.LevelNone {
		secondOpinion = make(chan *safety.Assessment, 1)
		go func() {
			raised, flagged := s.secondOpinion(ctx, userID, conversationID, content)
			if flagged {
				secondOpinion <- &raised
				return
			}
			secondOpinion <- nil
		}()
	}

	previous := previousUserMessage(recent, content)
	retrievalQuery := queryunderstanding.Resolve(content, previous)
	intent := queryunderstanding.Classify(content, time.Now().UTC())
	journalLimit, memoryLimit := 8, 5
	switch intent {
	case queryunderstanding.IntentTemporal:
		journalLimit, memoryLimit = 10, 3
	case queryunderstanding.IntentMemory:
		journalLimit, memoryLimit = 6, 8
	case queryunderstanding.IntentEmotion:
		journalLimit, memoryLimit = 8, 6
	}
	if queryunderstanding.IsSynthesisQuery(content) {
		journalLimit = queryunderstanding.SynthesisJournalLimit
	}

	var retrieved []journal.RetrievedJournal
	if allowJournals {
		retrieved, err = s.retrieval.Retrieve(ctx, userID, retrievalQuery, journalLimit)
		if err != nil {
			s.log.WarnContext(ctx, "companion context retrieval failed",
				slog.String("conversation_id", conversationID),
				slog.String("error", err.Error()),
			)
			retrieved = nil
		}
	}

	var memoriesUsed []memory.RetrievedMemory
	if allowMemories {
		memoriesUsed, err = s.retrieveMemories(ctx, userID, retrievalQuery, memoryLimit)
		if err != nil {
			s.log.WarnContext(ctx, "companion memory retrieval failed",
				slog.String("conversation_id", conversationID),
				slog.String("error", err.Error()),
			)
			memoriesUsed = nil
		}
	}
	if replaced != nil && len(memoriesUsed) > 0 {
		memoriesUsed = s.withoutReplaced(ctx, conversationID, replaced, memoriesUsed)
	}
	trackerContext := ""
	if s.trackers != nil {
		trackerContext, err = s.trackers.CompanionContext(ctx, userID)
		if err != nil {
			// A habit someone is trying to stop is sensitive: when unsure, leave it out.
			s.log.WarnContext(ctx, "companion tracker context failed; leaving it out",
				slog.String("conversation_id", conversationID),
				slog.String("error", err.Error()),
			)
			trackerContext = ""
		}
	}
	s.log.DebugContext(ctx, "companion retrieval intent",
		slog.String("trace_id", requestid.From(ctx)),
		slog.String("conversation_id", conversationID),
		slog.String("intent", string(intent)),
		slog.Bool("resolved_query", retrievalQuery != content),
	)
	sources := companionSources(retrieved)
	s.recordContextMetrics(len(retrieved), len(memoriesUsed))

	var (
		summaryText string
		recalled    []Message
	)
	if summary, err := s.summaryContext(ctx, conversationID, replaced); err != nil {
		s.log.WarnContext(ctx, "conversation summary load failed",
			slog.String("conversation_id", conversationID),
			slog.String("error", err.Error()),
		)
	} else if summary != nil {
		summaryText = summary.Summary
	}
	if s.messageEmbeddings != nil && len(recent) >= 20 {
		response, err := s.messageEmbeddings.Embed(ctx, ai.EmbeddingRequest{
			Model: s.messageEmbeddingModel,
			Texts: []string{retrievalQuery},
		})
		if err != nil {
			s.log.WarnContext(ctx, "conversation recall embedding failed",
				slog.String("conversation_id", conversationID),
				slog.String("error", err.Error()),
			)
		} else if len(response.Embeddings) == 1 {
			recalled, err = s.repo.RecallMessages(
				ctx,
				userID,
				conversationID,
				pgvector.Format(response.Embeddings[0]),
				s.messageEmbeddingModel,
				recent[0].CreatedAt,
				recent[0].ID,
				messageRecallLimit,
			)
			if err != nil {
				s.log.WarnContext(ctx, "conversation recall failed",
					slog.String("conversation_id", conversationID),
					slog.String("error", err.Error()),
				)
			}
		}
	}

	flaggedByClassifier := false
	if secondOpinion != nil {
		if raised := <-secondOpinion; raised != nil {
			assessment, flaggedByClassifier = *raised, true
			safetyNote = s.safety.ElevatedInstruction(language, timezone, assessment.Category)
		}
	}

	person, err := s.repo.AboutPerson(ctx, userID)
	if err != nil {
		// Optional detail: a reply without it is still a good reply.
		s.log.WarnContext(ctx, "companion profile context failed; leaving it out",
			slog.String("conversation_id", conversationID),
			slog.String("error", err.Error()),
		)
		person = Person{}
	}

	systemPrompt, err := BuildSystemPromptWithTrackers(language, style, retrieved, memoriesUsed, trackerContext,
		person.promptBlock(timezone, time.Now()), safetyNote,
		s.safety.HelpContacts(language, timezone))
	if err != nil {
		return nil, err
	}
	if conversationContext := BuildConversationContext(summaryText, recalled); conversationContext != "" {
		systemPrompt += "\n\n" + conversationContext
	}

	// Never for a message with any risk: the answer is then about safety.
	var found []reference.Reference
	if assessment.Level == safety.LevelNone {
		var searched bool
		if found, searched = s.lookUp(ctx, userID, conversationID, previous, content); searched {
			systemPrompt += "\n\n" + buildReferenceContext(found)
		}
	}

	history := BuildMessages(recent, historyTokenBudget)
	if len(history) == 0 {
		history = []ai.Message{{Role: ai.RoleUser, Content: content}}
	}

	started := time.Now()
	response, err := completeReply(ctx, s.llm, ai.GenerateRequest{
		Model:       s.model,
		System:      systemPrompt,
		Messages:    history,
		Temperature: 0.7,
		MaxTokens:   maxOutputTokens,
		SessionID:   conversationID,
	}, language, continueWithin)
	latency := time.Since(started)
	s.recordGenerationLatency(latency)
	referenceID := conversationID
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil, apierrors.Conflict("The send was stopped.")
		}
		s.recordGenerationError(ai.ErrorCategory(err))
		if s.usage != nil {
			s.usage.Record(ctx, aiusage.Event{
				UserID:        userID,
				Operation:     aiusage.OperationCompanion,
				Provider:      s.provider,
				Model:         s.model,
				Latency:       latency,
				Success:       false,
				ErrorCategory: ai.ErrorCategory(err),
				ReferenceID:   &referenceID,
			})
		}
		s.log.WarnContext(ctx, "companion generation failed",
			slog.String("trace_id", requestid.From(ctx)),
			slog.String("conversation_id", conversationID),
			slog.String("error", err.Error()),
		)
		return nil, upstreamError(err)
	}
	if s.usage != nil {
		s.usage.Record(ctx, aiusage.Event{
			UserID:       userID,
			Operation:    aiusage.OperationCompanion,
			Provider:     s.provider,
			Model:        response.Model,
			InputTokens:  response.Usage.InputTokens,
			OutputTokens: response.Usage.OutputTokens,
			Latency:      latency,
			Success:      true,
			ReferenceID:  &referenceID,
		})
	}

	if response.HitLimit {
		s.log.WarnContext(ctx, "companion reply hit the output limit",
			slog.String("conversation_id", conversationID),
			slog.Int("output_tokens", response.Usage.OutputTokens),
			slog.Bool("still_cut", response.Cut),
		)
	}

	assistantContent := response.Content
	if assessment.Level == safety.LevelElevated {
		assistantContent = s.safety.EnsureElevatedFooter(assistantContent, language, timezone)
	}

	assistantID, err := ids.New()
	if err != nil {
		return nil, err
	}
	assistantTime := s.now().UTC()

	metadataValues := map[string]any{
		"model":                     response.Model,
		"prompt_version":            prompts.CompanionVersion,
		"input_tokens":              response.Usage.InputTokens,
		"output_tokens":             response.Usage.OutputTokens,
		"journals_used":             len(retrieved),
		"memories_used":             len(memoriesUsed),
		"conversation_summary_used": summaryText != "",
		"recalled_messages":         len(recalled),
	}
	if response.HitLimit {
		metadataValues["output_limit_hit"] = true
		metadataValues["cut"] = response.Cut
	}
	if len(sources) > 0 {
		metadataValues["sources"] = sources
	}
	if len(found) > 0 {
		metadataValues["references"] = reference.Views(found)
	}
	if assessment.Level != safety.LevelNone {
		metadataValues["safety_level"] = assessment.Level
		metadataValues["safety_category"] = assessment.Category
	}
	if flaggedByClassifier {
		metadataValues["safety_source"] = "classifier"
		metadataValues["safety_prompt_version"] = prompts.SafetyClassifierVersion
	}
	metadata, err := json.Marshal(metadataValues)
	if err != nil {
		return nil, err
	}

	assistant := &Message{
		ID:             assistantID,
		ConversationID: conversationID,
		UserID:         userID,
		Role:           RoleAssistant,
		Content:        assistantContent,
		Metadata:       metadata,
		CreatedAt:      assistantTime,
	}

	payload := &SendPayload{
		UserMessage:      newMessageView(persistedUser),
		AssistantMessage: newMessageView(assistant),
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	err = s.repo.Transaction(ctx, func(tx *gorm.DB) error {
		if err := s.settleSendTx(ctx, tx, persistedUser, replaced); err != nil {
			return err
		}
		if _, err := s.repo.CreateMessageTx(tx, assistant); err != nil {
			return err
		}
		if err := s.repo.UpdateConversationTimestamp(tx, conversationID, assistantTime); err != nil {
			return err
		}
		if err := s.repo.CompleteIdempotency(tx, record.ID, 200, body); err != nil {
			return err
		}
		if s.jobs == nil || assessment.Level != safety.LevelNone {
			return nil
		}
		if s.messageEmbeddingModel != "" {
			if err := s.jobs.EnqueueMessageEmbedding(
				ctx, tx, userID, conversationID, persistedUser.ID,
				messageContentHash(persistedUser.Content), s.messageEmbeddingModel, assistantTime,
			); err != nil {
				return err
			}
			if err := s.jobs.EnqueueMessageEmbedding(
				ctx, tx, userID, conversationID, assistant.ID,
				messageContentHash(assistantContent), s.messageEmbeddingModel, assistantTime,
			); err != nil {
				return err
			}
		}
		return s.jobs.EnqueueMessageMemoryExtraction(
			ctx,
			tx,
			userID,
			persistedUser.ID,
			hashContent(persistedUser.Content),
			assistantTime,
		)
	})
	if err != nil {
		return nil, err
	}
	answered = true

	if s.jobs != nil && assessment.Level == safety.LevelNone {
		count, countErr := s.repo.MessageCount(ctx, conversationID)
		if countErr != nil {
			s.log.WarnContext(ctx, "conversation message count failed",
				slog.String("conversation_id", conversationID),
				slog.String("error", countErr.Error()),
			)
		} else if count >= summaryTriggerMessages {
			if err := s.jobs.EnqueueConversationSummary(
				ctx, nil, userID, conversationID, assistant.ID, assistantTime,
			); err != nil {
				s.log.WarnContext(ctx, "conversation summary enqueue failed",
					slog.String("conversation_id", conversationID),
					slog.String("error", err.Error()),
				)
			}
		}
	}

	s.recordCitationMetrics(len(sources))
	s.recordConversationMemoryMetrics(summaryText != "", len(recalled))
	s.log.InfoContext(ctx, "companion message completed",
		slog.String("conversation_id", conversationID),
		slog.String("user_id", userID),
		slog.String("model", response.Model),
		slog.Int("input_tokens", response.Usage.InputTokens),
		slog.Int("output_tokens", response.Usage.OutputTokens),
	)

	return payload, nil
}

const abandonTimeout = 5 * time.Second

// abandonSend runs after the request may already be canceled, so it does not use
// the request's cancellation.
func (s *Service) abandonSend(ctx context.Context, conversationID, recordID, messageID string) {
	if errors.Is(ctx.Err(), context.Canceled) {
		s.log.InfoContext(ctx, "companion send stopped by the client",
			slog.String("conversation_id", conversationID))
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), abandonTimeout)
	defer cancel()
	if err := s.repo.AbandonSend(cleanup, recordID, messageID); err != nil {
		s.log.WarnContext(ctx, "companion send cleanup failed",
			slog.String("conversation_id", conversationID),
			slog.String("error", err.Error()))
	}
}

// FeedbackInput is a validated Companion feedback request.
type FeedbackInput struct {
	Helpful       bool
	SourceCorrect *bool
}

// Feedback appends a user assessment to an owned assistant message.
func (s *Service) Feedback(ctx context.Context, userID, messageID string, input FeedbackInput) (*MessageFeedbackView, error) {
	message, err := s.repo.GetAssistantMessage(ctx, userID, messageID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, messageNotFound()
	}
	if err != nil {
		return nil, err
	}

	if input.SourceCorrect != nil && len(messageSources(message.Metadata)) == 0 {
		return nil, apierrors.Validation("The request is invalid.", apierrors.Detail{
			Field:   "source_correct",
			Code:    "SOURCE_UNAVAILABLE",
			Message: "Source correctness can only be submitted for an answer with sources.",
		})
	}

	id, err := ids.New()
	if err != nil {
		return nil, err
	}
	feedback := &MessageFeedback{
		ID:            id,
		MessageID:     message.ID,
		UserID:        userID,
		Helpful:       input.Helpful,
		SourceCorrect: input.SourceCorrect,
		CreatedAt:     s.now().UTC(),
	}
	if err := s.repo.AddMessageFeedback(ctx, feedback); err != nil {
		return nil, err
	}
	s.recordFeedbackMetrics(feedback)

	return &MessageFeedbackView{
		ID:            feedback.ID,
		MessageID:     feedback.MessageID,
		Helpful:       feedback.Helpful,
		SourceCorrect: feedback.SourceCorrect,
		CreatedAt:     feedback.CreatedAt,
	}, nil
}

func (s *Service) sendSafetyResponse(
	ctx context.Context,
	userID, conversationID string,
	record *IdempotencyRecord,
	persistedUser *Message,
	replaced *messageBoundary,
	language, timezone string,
	assessment safety.Assessment,
) (*SendPayload, error) {
	assistantID, err := ids.New()
	if err != nil {
		return nil, err
	}
	assistantTime := s.now().UTC()
	content := s.safety.EscalationMessage(language, timezone)

	metadata, err := json.Marshal(map[string]any{
		"model":           "safety/escalation",
		"prompt_version":  "safety/v1",
		"safety_level":    assessment.Level,
		"safety_category": assessment.Category,
		"input_tokens":    0,
		"output_tokens":   0,
	})
	if err != nil {
		return nil, err
	}

	assistant := &Message{
		ID:             assistantID,
		ConversationID: conversationID,
		UserID:         userID,
		Role:           RoleAssistant,
		Content:        content,
		Metadata:       metadata,
		CreatedAt:      assistantTime,
	}
	payload := &SendPayload{
		UserMessage:      newMessageView(persistedUser),
		AssistantMessage: newMessageView(assistant),
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	err = s.repo.Transaction(ctx, func(tx *gorm.DB) error {
		if err := s.settleSendTx(ctx, tx, persistedUser, replaced); err != nil {
			return err
		}
		if _, err := s.repo.CreateMessageTx(tx, assistant); err != nil {
			return err
		}
		if err := s.repo.UpdateConversationTimestamp(tx, conversationID, assistantTime); err != nil {
			return err
		}
		return s.repo.CompleteIdempotency(tx, record.ID, 200, body)
	})
	if err != nil {
		return nil, err
	}

	s.log.InfoContext(ctx, "companion safety escalation",
		slog.String("conversation_id", conversationID),
		slog.String("user_id", userID),
		slog.String("safety_level", string(assessment.Level)),
		slog.String("safety_category", assessment.Category),
	)

	return payload, nil
}

// companionSources returns a bounded, de-duplicated journal source list.
// Retrieval may contain multiple chunks from one journal; citations should
// expose one entry per journal. Only journal metadata and a short excerpt are
// exposed, never retrieval scores or memory content.
func companionSources(journals []journal.RetrievedJournal) []SourceView {
	sources := make([]SourceView, 0, min(len(journals), maxCompanionSources))
	seen := make(map[string]struct{}, len(journals))
	for _, item := range journals {
		if _, exists := seen[item.JournalID]; exists {
			continue
		}
		seen[item.JournalID] = struct{}{}

		text := item.Excerpt
		if strings.TrimSpace(text) == "" {
			text = item.Content
		}
		sources = append(sources, SourceView{
			JournalID: item.JournalID,
			Date:      item.EntryDate.Format("2006-01-02"),
			Title:     item.Title,
			Snippet:   companionSnippet(text),
		})
		if len(sources) >= maxCompanionSources {
			break
		}
	}
	return sources
}

func companionSnippet(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if len(runes) <= maxCompanionSnippetRunes {
		return text
	}
	return strings.TrimSpace(string(runes[:maxCompanionSnippetRunes-1])) + "…"
}

func (s *Service) recordContextMetrics(journals, memories int) {
	if s.metrics == nil {
		return
	}
	sources := journals + memories
	covered := "false"
	if sources > 0 {
		covered = "true"
	}
	s.metrics.IncCounter("generation_context_coverage_total", observability.Labels{
		"operation": "companion",
		"covered":   covered,
	}, 1)
	s.metrics.ObserveHistogram("generation_sources", observability.Labels{
		"operation": "companion",
	}, float64(sources), observability.CountBuckets)
}

func (s *Service) recordCitationMetrics(sources int) {
	if s.metrics == nil {
		return
	}
	covered := "false"
	if sources > 0 {
		covered = "true"
	}
	s.metrics.IncCounter("generation_citation_coverage_total", observability.Labels{
		"operation": "companion",
		"covered":   covered,
	}, 1)
	s.metrics.ObserveHistogram("generation_citation_sources", observability.Labels{
		"operation": "companion",
	}, float64(sources), observability.CountBuckets)
}

func (s *Service) recordConversationMemoryMetrics(summaryUsed bool, recalled int) {
	if s.metrics == nil {
		return
	}
	used := "false"
	if summaryUsed {
		used = "true"
	}
	s.metrics.IncCounter("generation_conversation_summary_total", observability.Labels{
		"operation": "companion",
		"used":      used,
	}, 1)
	s.metrics.ObserveHistogram("generation_recalled_messages", observability.Labels{
		"operation": "companion",
	}, float64(recalled), observability.CountBuckets)
}

func (s *Service) recordFeedbackMetrics(feedback *MessageFeedback) {
	if s.metrics == nil {
		return
	}
	helpful := "false"
	if feedback.Helpful {
		helpful = "true"
	}
	sourceCorrect := "unset"
	if feedback.SourceCorrect != nil {
		sourceCorrect = "false"
		if *feedback.SourceCorrect {
			sourceCorrect = "true"
		}
	}
	s.metrics.IncCounter("message_feedback_total", observability.Labels{
		"helpful":        helpful,
		"source_correct": sourceCorrect,
	}, 1)
}

func (s *Service) recordGenerationLatency(latency time.Duration) {
	if s.metrics == nil {
		return
	}
	s.metrics.ObserveHistogram("generation_duration_seconds", observability.Labels{
		"operation": "companion",
	}, latency.Seconds(), observability.GenerationDurationBuckets)
}

func (s *Service) recordGenerationError(category string) {
	if s.metrics == nil {
		return
	}
	s.metrics.IncCounter("generation_errors_total", observability.Labels{
		"operation":      "companion",
		"error_category": category,
	}, 1)
}

func (s *Service) retrieveMemories(ctx context.Context, userID, content string, limit int) ([]memory.RetrievedMemory, error) {
	if s.memories == nil {
		return nil, nil
	}
	return s.memories.Retrieve(ctx, userID, content, limit)
}

func previousUserMessage(recent []Message, current string) string {
	current = strings.TrimSpace(current)
	for index := len(recent) - 1; index >= 0; index-- {
		message := recent[index]
		if message.Role != RoleUser {
			continue
		}
		content := strings.TrimSpace(message.Content)
		if content == "" || content == current {
			continue
		}
		return content
	}
	return ""
}

func (s *Service) enforceRateLimit(ctx context.Context, userID string) error {
	if s.limiter == nil {
		return nil
	}
	decision, err := s.limiter.Check(ctx, companionRateLimitKey, userID, s.limits.CompanionPerMinute, time.Minute)
	if err != nil {
		return err
	}
	if !decision.Allowed {
		return apierrors.RateLimited(decision.RetryAfter)
	}
	return s.limiter.Record(ctx, companionRateLimitKey, userID)
}

func validateContent(content string) error {
	if strings.TrimSpace(content) == "" {
		return apierrors.Validation("The request is invalid.", apierrors.Detail{
			Field:   "content",
			Code:    "REQUIRED",
			Message: "Message content must not be empty.",
		})
	}
	if utf8.RuneCountInString(content) > 20000 {
		return apierrors.Validation("The request is invalid.", apierrors.Detail{
			Field:   "content",
			Code:    "TOO_LONG",
			Message: "Message content must be at most 20000 characters.",
		})
	}
	return nil
}

func hashContent(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func clampLimit(limit int) int {
	if limit <= 0 {
		return defaultPageLimit
	}
	if limit > conversationPageLimit {
		return conversationPageLimit
	}
	return limit
}

func reverseMessages(messages []Message) {
	for left, right := 0, len(messages)-1; left < right; left, right = left+1, right-1 {
		messages[left], messages[right] = messages[right], messages[left]
	}
}

func conversationNotFound() *apierrors.Error {
	return apierrors.NotFound("The conversation was not found.")
}

func errSendWithdrawn() *apierrors.Error {
	return apierrors.Conflict("The message was deleted before the reply was ready.")
}

// recentContext returns the newest messages in chronological order, without the
// ones a replacing send is about to drop.
func (s *Service) recentContext(ctx context.Context, sent *Message, replaced *messageBoundary) ([]Message, error) {
	if replaced == nil {
		recent, err := s.repo.RecentMessages(ctx, sent.ConversationID, RecentMessageWindow)
		if err != nil {
			return nil, err
		}
		reverseMessages(recent)
		return recent, nil
	}
	recent, err := s.repo.MessagesBefore(ctx, sent.ConversationID, replaced.CreatedAt, replaced.ID, RecentMessageWindow-1)
	if err != nil {
		return nil, err
	}
	reverseMessages(recent)
	return append(recent, *sent), nil
}

func (s *Service) summaryContext(ctx context.Context, conversationID string, replaced *messageBoundary) (*ConversationSummary, error) {
	if replaced == nil {
		return s.repo.LatestSummary(ctx, conversationID)
	}
	return s.repo.SummaryBefore(ctx, conversationID, replaced.CreatedAt)
}

// withoutReplaced leaves out memories that only the replaced messages support.
func (s *Service) withoutReplaced(
	ctx context.Context,
	conversationID string,
	replaced *messageBoundary,
	memories []memory.RetrievedMemory,
) []memory.RetrievedMemory {
	used := make([]string, 0, len(memories))
	for _, item := range memories {
		used = append(used, item.ID)
	}
	gone, err := s.repo.MemoriesOnlyFrom(ctx, conversationID, replaced.CreatedAt, replaced.ID, used)
	if err != nil {
		s.log.WarnContext(ctx, "replaced memory lookup failed; leaving memories out",
			slog.String("conversation_id", conversationID),
			slog.String("error", err.Error()))
		return nil
	}
	kept := memories[:0]
	for _, item := range memories {
		if !gone[item.ID] {
			kept = append(kept, item)
		}
	}
	return kept
}

func messageNotFound() *apierrors.Error {
	return apierrors.NotFound("The message was not found.")
}

func invalidCursor(field string) *apierrors.Error {
	return apierrors.Validation("The request is invalid.", apierrors.Detail{
		Field:   field,
		Code:    "INVALID",
		Message: "The cursor is invalid.",
	})
}

func upstreamError(err error) *apierrors.Error {
	if errors.Is(err, ai.ErrTimeout) {
		return apierrors.UpstreamTimeout()
	}
	return apierrors.BadGateway("The companion is temporarily unavailable.")
}

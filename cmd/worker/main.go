package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"gorm.io/gorm"

	"github.com/ridwanafazn/sela-server/internal/config"
	"github.com/ridwanafazn/sela-server/internal/modules/account"
	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/conversation"
	"github.com/ridwanafazn/sela-server/internal/modules/insight"
	"github.com/ridwanafazn/sela-server/internal/modules/job"
	"github.com/ridwanafazn/sela-server/internal/modules/journal"
	"github.com/ridwanafazn/sela-server/internal/modules/journalanalysis"
	"github.com/ridwanafazn/sela-server/internal/modules/memory"
	"github.com/ridwanafazn/sela-server/internal/modules/privacy"
	"github.com/ridwanafazn/sela-server/internal/modules/theme"
	"github.com/ridwanafazn/sela-server/internal/modules/tracker"
	"github.com/ridwanafazn/sela-server/internal/platform/aiusage"
	"github.com/ridwanafazn/sela-server/internal/platform/consent"
	"github.com/ridwanafazn/sela-server/internal/platform/database"
	"github.com/ridwanafazn/sela-server/internal/platform/logger"
	"github.com/ridwanafazn/sela-server/internal/platform/reference"
	"github.com/ridwanafazn/sela-server/internal/platform/safety"
	"github.com/ridwanafazn/sela-server/prompts"
)

const backfillPageSize = 200

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "worker: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	once := flag.Bool("once", false, "process the currently available jobs and exit")
	backfill := flag.Bool("backfill", false, "enqueue embedding and memory extraction jobs for all active journals, then exit")
	backfillJournals := flag.Bool("backfill-journals", false, "enqueue embedding jobs only (no memory extraction) for all active journals, then exit")
	backfillMemory := flag.Bool("backfill-memory", false, "enqueue embedding jobs for all active and candidate memories, then exit")
	backfillMessages := flag.Bool("backfill-messages", false, "enqueue embedding jobs for all messages in active conversations, then exit")
	schedules := flag.Bool("schedules", false, "enqueue due weekly and monthly insight jobs, then exit")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	log := logger.New(cfg.Log, cfg.App.Name, "worker")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		return err
	}
	defer func() {
		_ = db.Close()
	}()

	if *backfill {
		return runBackfill(ctx, cfg, db, log, true)
	}
	if *backfillJournals {
		return runBackfill(ctx, cfg, db, log, false)
	}
	if *backfillMemory {
		return runMemoryBackfill(ctx, cfg, db, log)
	}
	if *backfillMessages {
		return runMessageBackfill(ctx, cfg, db, log)
	}

	usageService := aiusage.NewService(
		db.Gorm,
		aiusage.Prices{
			InputPerMillion:     cfg.AI.InputCostPerMillion,
			OutputPerMillion:    cfg.AI.OutputCostPerMillion,
			EmbeddingPerMillion: cfg.AI.EmbeddingCostPerMillion,
		},
		aiusage.Budgets{
			UserMonthlyUSD:   cfg.AI.UserMonthlyBudgetUSD,
			GlobalMonthlyUSD: cfg.AI.GlobalMonthlyBudgetUSD,
		},
		log,
	)

	consentLookup := consent.ForConfig(db.Gorm, cfg.PrePublic.RequireConsentForAI, cfg.PrePublic.TermsVersion, cfg.PrePublic.PrivacyVersion)

	if *schedules {
		scheduleService := insight.NewScheduleService(
			insight.NewRepository(db.Gorm),
			job.NewQueue(db.Gorm),
			usageService,
			log,
		).WithConsent(consentLookup)
		result, err := scheduleService.FanOutDue(ctx)
		if err != nil {
			return err
		}
		log.Info("scheduled insight fan-out completed",
			slog.Int("due", result.Due),
			slog.Int("enqueued", result.Enqueued),
			slog.Int("existing", result.Existing),
			slog.Int("failed", result.Failed),
		)
		return nil
	}

	embeddings, err := ai.NewEmbedding(ctx, cfg.AI)
	if err != nil {
		return err
	}
	llm, err := ai.NewLLM(cfg.AI)
	if err != nil {
		return err
	}

	embeddingModel := cfg.AI.EmbeddingModelName()
	privacyService := privacy.NewService(privacy.NewRepository(db.Gorm), log).WithConsent(consentLookup)

	embeddingService := journal.NewEmbeddingService(
		journal.NewRepository(db.Gorm),
		embeddings,
		embeddingModel,
		cfg.AI.EmbeddingProvider,
		cfg.AI.EmbeddingDimension,
		usageService,
		log,
	)
	extractionService := memory.NewExtractionService(
		memory.NewRepository(db.Gorm),
		llm,
		cfg.AI.Model,
		cfg.AI.Provider,
		usageService,
		log,
	).WithPrivacy(privacyService)
	themeExtraction := theme.NewExtractionService(
		theme.NewRepository(db.Gorm),
		llm,
		cfg.AI.Model,
		cfg.AI.Provider,
		usageService,
		privacyService,
		log,
	)
	// Insights read a user's habit trackers only when that user allowed it; the
	// privacy service is the gate.
	trackerService := tracker.NewService(tracker.NewRepository(db.Gorm), log).WithContextGate(privacyService)
	safetyService, err := safety.NewService(cfg.Safety.ResourcesFile)
	if err != nil {
		return fmt.Errorf("load safety resources: %w", err)
	}
	insightGeneration := insight.NewGenerationService(
		insight.NewRepository(db.Gorm),
		llm,
		cfg.AI.Model,
		cfg.AI.Provider,
		usageService,
		log,
	).WithPrivacy(privacyService).WithTrackers(trackerService).WithHelpContacts(safetyService)
	if cfg.Reference.Enabled {
		insightGeneration.WithReferences(reference.NewWeb(cfg.Reference.OpenAlexAPIKey))
	}
	analysisGeneration := journalanalysis.NewGenerationService(
		journalanalysis.NewRepository(db.Gorm),
		journal.NewRepository(db.Gorm),
		llm,
		cfg.AI.Model,
		cfg.AI.Provider,
		usageService,
		log,
	)
	accountRepository := account.NewRepository(db.Gorm)

	queue := job.NewQueue(db.Gorm)
	memoryEmbeddingService := memory.NewEmbeddingService(
		memory.NewRepository(db.Gorm),
		embeddings,
		embeddingModel,
		cfg.AI.EmbeddingDimension,
		log,
	)
	conversationRepo := conversation.NewRepository(db.Gorm)
	messageEmbeddingService := conversation.NewMessageEmbeddingService(
		conversationRepo,
		embeddings,
		embeddingModel,
		cfg.AI.EmbeddingDimension,
		log,
	)
	summaryService := conversation.NewSummaryService(
		conversationRepo,
		llm,
		cfg.AI.Model,
		cfg.AI.Provider,
		usageService,
		log,
	)
	extractionService.WithEmbeddingJobs(queue, embeddingModel)
	handlers := map[string]job.Handler{
		job.TypeJournalEmbedding: job.HandlerFunc(func(ctx context.Context, claimed *job.Job) error {
			var payload struct {
				JournalID string `json:"journal_id"`
			}
			if err := json.Unmarshal(claimed.Payload, &payload); err != nil {
				return fmt.Errorf("%w: decode embedding payload: %v", ai.ErrInvalidRequest, err)
			}
			if payload.JournalID == "" {
				return fmt.Errorf("%w: embedding payload is missing journal_id", ai.ErrInvalidRequest)
			}
			return embeddingService.ProcessJournal(ctx, payload.JournalID)
		}),
		job.TypeMemoryEmbedding: job.HandlerFunc(func(ctx context.Context, claimed *job.Job) error {
			var payload struct {
				MemoryID string `json:"memory_id"`
			}
			if err := json.Unmarshal(claimed.Payload, &payload); err != nil {
				return fmt.Errorf("%w: decode memory embedding payload: %v", ai.ErrInvalidRequest, err)
			}
			if payload.MemoryID == "" {
				return fmt.Errorf("%w: memory embedding payload is missing memory_id", ai.ErrInvalidRequest)
			}
			return memoryEmbeddingService.ProcessMemory(ctx, payload.MemoryID)
		}),
		job.TypeMessageEmbedding: job.HandlerFunc(func(ctx context.Context, claimed *job.Job) error {
			var payload struct {
				MessageID string `json:"message_id"`
			}
			if err := json.Unmarshal(claimed.Payload, &payload); err != nil {
				return fmt.Errorf("%w: decode message embedding payload: %v", ai.ErrInvalidRequest, err)
			}
			if payload.MessageID == "" {
				return fmt.Errorf("%w: message embedding payload is missing message_id", ai.ErrInvalidRequest)
			}
			return messageEmbeddingService.ProcessMessage(ctx, payload.MessageID)
		}),
		job.TypeConversationSummary: job.HandlerFunc(func(ctx context.Context, claimed *job.Job) error {
			if claimed.UserID == nil || *claimed.UserID == "" {
				return fmt.Errorf("%w: conversation summary job is missing user_id", ai.ErrInvalidRequest)
			}
			var payload struct {
				ConversationID string `json:"conversation_id"`
			}
			if err := json.Unmarshal(claimed.Payload, &payload); err != nil {
				return fmt.Errorf("%w: decode conversation summary payload: %v", ai.ErrInvalidRequest, err)
			}
			if payload.ConversationID == "" {
				return fmt.Errorf("%w: conversation summary payload is missing conversation_id", ai.ErrInvalidRequest)
			}
			return summaryService.Process(ctx, *claimed.UserID, payload.ConversationID)
		}),
		job.TypeJournalMemoryExtraction: job.HandlerFunc(func(ctx context.Context, claimed *job.Job) error {
			var payload struct {
				JournalID string `json:"journal_id"`
			}
			if err := json.Unmarshal(claimed.Payload, &payload); err != nil {
				return fmt.Errorf("%w: decode memory extraction payload: %v", ai.ErrInvalidRequest, err)
			}
			if payload.JournalID == "" {
				return fmt.Errorf("%w: memory extraction payload is missing journal_id", ai.ErrInvalidRequest)
			}
			return extractionService.ProcessJournal(ctx, payload.JournalID)
		}),
		job.TypeJournalThemeExtraction: job.HandlerFunc(func(ctx context.Context, claimed *job.Job) error {
			var payload struct {
				JournalID string `json:"journal_id"`
			}
			if err := json.Unmarshal(claimed.Payload, &payload); err != nil {
				return fmt.Errorf("%w: decode theme extraction payload: %v", ai.ErrInvalidRequest, err)
			}
			if payload.JournalID == "" {
				return fmt.Errorf("%w: theme extraction payload is missing journal_id", ai.ErrInvalidRequest)
			}
			return themeExtraction.ProcessJournal(ctx, payload.JournalID)
		}),
		job.TypeThemeBackfill: job.HandlerFunc(func(ctx context.Context, claimed *job.Job) error {
			if claimed.UserID == nil || *claimed.UserID == "" {
				return fmt.Errorf("%w: theme backfill job is missing user_id", ai.ErrInvalidRequest)
			}
			return themeExtraction.ProcessBacklog(ctx, *claimed.UserID)
		}),
		job.TypeMessageMemoryExtraction: job.HandlerFunc(func(ctx context.Context, claimed *job.Job) error {
			var payload struct {
				MessageID string `json:"message_id"`
			}
			if err := json.Unmarshal(claimed.Payload, &payload); err != nil {
				return fmt.Errorf("%w: decode message extraction payload: %v", ai.ErrInvalidRequest, err)
			}
			if payload.MessageID == "" {
				return fmt.Errorf("%w: message extraction payload is missing message_id", ai.ErrInvalidRequest)
			}
			return extractionService.ProcessMessage(ctx, payload.MessageID)
		}),
		job.TypeInsightGenerate: job.HandlerFunc(func(ctx context.Context, claimed *job.Job) error {
			if claimed.UserID == nil || *claimed.UserID == "" {
				return fmt.Errorf("%w: insight job is missing user_id", ai.ErrInvalidRequest)
			}
			var payload insight.JobPayload
			if err := json.Unmarshal(claimed.Payload, &payload); err != nil {
				return fmt.Errorf("%w: decode insight payload: %v", ai.ErrInvalidRequest, err)
			}
			result, err := insightGeneration.Process(ctx, claimed.ID, *claimed.UserID, payload)
			if err != nil {
				return err
			}
			return queue.SetResult(ctx, claimed.ID, result)
		}),
		job.TypeJournalAnalysis: job.HandlerFunc(func(ctx context.Context, claimed *job.Job) error {
			if claimed.UserID == nil || *claimed.UserID == "" {
				return fmt.Errorf("%w: journal analysis job is missing user_id", ai.ErrInvalidRequest)
			}
			var payload journalanalysis.JobPayload
			if err := json.Unmarshal(claimed.Payload, &payload); err != nil {
				return fmt.Errorf("%w: decode journal analysis payload: %v", ai.ErrInvalidRequest, err)
			}
			result, err := analysisGeneration.Process(ctx, claimed.ID, *claimed.UserID, payload)
			if err != nil {
				return err
			}
			return queue.SetResult(ctx, claimed.ID, result)
		}),
		job.TypeAccountDelete: job.HandlerFunc(func(ctx context.Context, claimed *job.Job) error {
			if claimed.UserID == nil || *claimed.UserID == "" {
				return fmt.Errorf("%w: account deletion job is missing user_id", ai.ErrInvalidRequest)
			}
			purged, err := accountRepository.Purge(ctx, *claimed.UserID)
			if err != nil {
				return err
			}
			log.InfoContext(ctx, "account purge completed",
				slog.String("job_id", claimed.ID),
				slog.Bool("purged", purged),
			)
			return nil
		}),
	}

	hostname, _ := os.Hostname()
	workerID := fmt.Sprintf("%s-%d", hostname, os.Getpid())
	worker := job.NewWorker(queue, handlers, workerID, 2*time.Second, log)

	log.Info("worker started",
		slog.String("worker_id", workerID),
		slog.Int("worker_concurrency", cfg.Worker.Concurrency),
		slog.String("embedding_provider", cfg.AI.EmbeddingProvider),
		slog.String("embedding_model", embeddingModel),
		slog.String("memory_prompt_version", prompts.MemoryExtractionVersion),
		slog.String("insight_prompt_version", prompts.InsightVersion),
		slog.String("theme_prompt_version", prompts.ThemeExtractionVersion),
		slog.String("journal_analysis_prompt_version", prompts.JournalAnalysisVersion),
		slog.String("conversation_summary_prompt_version", prompts.ConversationSummaryVersion),
	)

	if *once {
		for {
			processed, err := worker.ProcessOnce(ctx)
			if err != nil {
				return err
			}
			if !processed {
				return nil
			}
		}
	}

	return worker.RunConcurrent(ctx, cfg.Worker.Concurrency)
}

func runMemoryBackfill(ctx context.Context, cfg *config.Config, db *database.DB, log *slog.Logger) error {
	repository := memory.NewRepository(db.Gorm)
	queue := job.NewQueue(db.Gorm)
	embeddingModel := cfg.AI.EmbeddingModelName()
	now := time.Now().UTC()

	var afterID string
	var memories int
	for {
		targets, err := repository.EmbeddingBackfillTargets(ctx, afterID, backfillPageSize)
		if err != nil {
			return err
		}
		if len(targets) == 0 {
			break
		}
		for _, target := range targets {
			if err := queue.EnqueueMemoryEmbedding(ctx, nil, target.UserID, target.ID, memory.ContentHash(target.Content), embeddingModel, now); err != nil {
				return err
			}
			memories++
		}
		afterID = targets[len(targets)-1].ID
	}

	log.Info("memory backfill jobs enqueued",
		slog.Int("memories", memories),
		slog.String("embedding_model", embeddingModel),
	)
	return nil
}

func runMessageBackfill(ctx context.Context, cfg *config.Config, db *database.DB, log *slog.Logger) error {
	repository := conversation.NewRepository(db.Gorm)
	queue := job.NewQueue(db.Gorm)
	embeddingModel := cfg.AI.EmbeddingModelName()
	now := time.Now().UTC()

	var afterID string
	var messages int
	for {
		targets, err := repository.MessageBackfillTargets(ctx, afterID, backfillPageSize)
		if err != nil {
			return err
		}
		if len(targets) == 0 {
			break
		}
		for _, target := range targets {
			if err := queue.EnqueueMessageEmbedding(
				ctx, nil, target.UserID, target.ConversationID, target.ID,
				conversation.MessageContentHash(target.Content), embeddingModel, now,
			); err != nil {
				return err
			}
			messages++
		}
		afterID = targets[len(targets)-1].ID
	}

	log.Info("message backfill jobs enqueued",
		slog.Int("messages", messages),
		slog.String("embedding_model", embeddingModel),
	)
	return nil
}

// runBackfill enqueues one embedding job per active journal for the configured
// model. With extraction it also enqueues memory extraction, which calls the
// language model; leave it off when only the embedding model changed.
func runBackfill(ctx context.Context, cfg *config.Config, db *database.DB, log *slog.Logger, extraction bool) error {
	repository := journal.NewRepository(db.Gorm)
	queue := job.NewQueue(db.Gorm)
	embeddingModel := cfg.AI.EmbeddingModelName()
	now := time.Now().UTC()

	var afterID string
	var journals int
	for {
		targets, err := repository.ActiveForBackfill(ctx, afterID, backfillPageSize)
		if err != nil {
			return err
		}
		if len(targets) == 0 {
			break
		}

		for _, target := range targets {
			hash := journal.ContentHash(target.Content)
			err := db.Gorm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
				if err := queue.EnqueueJournalEmbeddingForModel(
					ctx, tx, target.UserID, target.ID, hash, embeddingModel,
					journal.DefaultChunkOptions().Version(), now,
				); err != nil {
					return err
				}
				if !extraction {
					return nil
				}
				return queue.EnqueueJournalMemoryExtractionForVersion(
					ctx, tx, target.UserID, target.ID, hash, prompts.MemoryExtractionVersion, now,
				)
			})
			if err != nil {
				return err
			}
			journals++
		}

		afterID = targets[len(targets)-1].ID
	}

	log.Info("backfill jobs enqueued",
		slog.Int("journals", journals),
		slog.String("embedding_model", embeddingModel),
		slog.String("memory_prompt_version", prompts.MemoryExtractionVersion),
	)
	return nil
}

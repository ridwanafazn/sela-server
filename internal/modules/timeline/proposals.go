package timeline

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/modules/insight"
	"github.com/ridwanafazn/sela-server/internal/modules/privacy"
	"github.com/ridwanafazn/sela-server/internal/platform/aiusage"
	"github.com/ridwanafazn/sela-server/internal/platform/safety"
	"github.com/ridwanafazn/sela-server/internal/shared/ids"
	"github.com/ridwanafazn/sela-server/internal/shared/prompttext"
	"github.com/ridwanafazn/sela-server/prompts"
)

const (
	week = 7 * 24 * time.Hour
	// retryAfter is how soon a failed run may be tried again.
	retryAfter = time.Hour
	// The first run reads what is already there; later runs read what is new.
	firstLookBack = 10 * 365 * 24 * time.Hour
	firstRun      = 8
	perRun        = 3
	itemRunes     = 600
	// The first run reads old writing whole enough to find what is told late in
	// a long entry.
	firstItemRunes = 3000
	journalLimit   = 60
	messageLimit   = 30
	memoryLimit    = 20
	stepLimit      = 15
)

// Source is one switch: what the person chose, and whether their privacy
// settings let it apply.
type Source struct {
	On      bool `json:"on"`
	Allowed bool `json:"allowed"`
}

// Sources are what the suggestions may read.
type Sources struct {
	Journals Source `json:"journals"`
	// Chats covers memories and Companion conversations.
	Chats Source `json:"chats"`
	// Habits covers trackers and finished steps.
	Habits Source `json:"habits"`
}

// Choices are the switches a person sets.
type Choices struct {
	Journals bool `json:"journals" gorm:"column:journals"`
	Chats    bool `json:"chats" gorm:"column:chats"`
	Habits   bool `json:"habits" gorm:"column:habits"`
}

// Overview is what the app shows above the line.
type Overview struct {
	Sources Sources `json:"sources"`
	// Added is how many moments this request put on the line.
	Added int `json:"added"`
}

// PrivacyGate is the part of the privacy settings the suggestions obey.
type PrivacyGate interface {
	AIContextMode(ctx context.Context, userID string) (string, error)
	TrackerContextAllowed(ctx context.Context, userID string) (bool, error)
}

// TrackerReader returns the block of habit tracker facts the user allowed.
type TrackerReader interface {
	AIContext(ctx context.Context, userID string) (string, error)
}

// Proposer fills the line from what the person allows, once a week.
type Proposer struct {
	db       *gorm.DB
	llm      ai.LLMProvider
	model    string
	provider string
	privacy  PrivacyGate
	trackers TrackerReader
	usage    *aiusage.Service
	log      *slog.Logger
	now      func() time.Time
}

// NewProposer creates the filling service. A nil llm never adds anything.
func NewProposer(
	db *gorm.DB,
	llm ai.LLMProvider,
	model, provider string,
	gate PrivacyGate,
	trackers TrackerReader,
	usage *aiusage.Service,
	log *slog.Logger,
) *Proposer {
	if log == nil {
		log = slog.Default()
	}
	return &Proposer{
		db: db, llm: llm, model: model, provider: provider, privacy: gate,
		trackers: trackers, usage: usage, log: log, now: time.Now,
	}
}

// Overview returns the source switches.
func (p *Proposer) Overview(ctx context.Context, userID string) (Overview, error) {
	sources, err := p.sources(ctx, userID)
	if err != nil {
		return Overview{}, err
	}
	return Overview{Sources: sources}, nil
}

// SetSources saves the switches. They apply from the next run.
func (p *Proposer) SetSources(ctx context.Context, userID string, choices Choices) (Overview, error) {
	if err := p.db.WithContext(ctx).Exec(
		`INSERT INTO life_moment_fill_settings (user_id, journals, chats, habits)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT (user_id) DO UPDATE SET journals = excluded.journals,
		   chats = excluded.chats, habits = excluded.habits`,
		userID, choices.Journals, choices.Chats, choices.Habits,
	).Error; err != nil {
		return Overview{}, fmt.Errorf("save proposal sources: %w", err)
	}
	return p.Overview(ctx, userID)
}

// Refresh adds moments when a week has passed, and returns the overview either
// way. A failed run is not an error for the caller.
func (p *Proposer) Refresh(ctx context.Context, userID string) (Overview, error) {
	// The run finishes even if the screen that asked for it is closed or gives up.
	added, err := p.run(context.WithoutCancel(ctx), userID)
	if err != nil {
		p.log.WarnContext(ctx, "timeline filling failed", slog.String("error", err.Error()))
	}
	overview, err := p.Overview(ctx, userID)
	overview.Added = added
	return overview, err
}

func (p *Proposer) run(ctx context.Context, userID string) (int, error) {
	if p.llm == nil {
		return 0, nil
	}
	sources, err := p.sources(ctx, userID)
	if err != nil {
		return 0, err
	}
	if !sources.Journals.used() && !sources.Chats.used() && !sources.Habits.used() {
		return 0, nil
	}
	db := p.db.WithContext(ctx)
	if p.usage != nil {
		if exhausted, err := p.usage.Exhausted(ctx, userID); err == nil && exhausted {
			return 0, nil
		}
	}

	now := p.now().UTC()
	var previous struct {
		LastRunAt *time.Time `gorm:"column:last_run_at"`
	}
	if err := db.Raw(
		`SELECT last_run_at FROM life_moment_fill_settings WHERE user_id = ?`, userID,
	).Scan(&previous).Error; err != nil {
		return 0, fmt.Errorf("load last run: %w", err)
	}
	// Claiming the week first keeps two screens from asking the model twice.
	claim := db.Exec(
		`INSERT INTO life_moment_fill_settings (user_id, last_run_at) VALUES (?, ?)
		 ON CONFLICT (user_id) DO UPDATE SET last_run_at = excluded.last_run_at
		 WHERE life_moment_fill_settings.last_run_at IS NULL
		    OR life_moment_fill_settings.last_run_at <= ?`,
		userID, now, now.Add(-week),
	)
	if claim.Error != nil {
		return 0, fmt.Errorf("claim run: %w", claim.Error)
	}
	if claim.RowsAffected == 0 {
		return 0, nil
	}
	release := func(at *time.Time) {
		if err := p.db.WithContext(context.WithoutCancel(ctx)).Exec(
			`UPDATE life_moment_fill_settings SET last_run_at = ? WHERE user_id = ?`, at, userID,
		).Error; err != nil {
			p.log.Warn("release timeline run", slog.String("error", err.Error()))
		}
	}

	since, length := now.Add(-firstLookBack), firstItemRunes
	if previous.LastRunAt != nil {
		length = itemRunes
		since = previous.LastRunAt.Add(-24 * time.Hour)
	}
	material, items, err := p.material(ctx, userID, sources, since, now, length)
	if err != nil {
		release(previous.LastRunAt)
		return 0, err
	}
	if len(items) == 0 {
		// Nothing to read does not use up the week.
		release(previous.LastRunAt)
		return 0, nil
	}
	limitNow := perRun
	if previous.LastRunAt == nil {
		limitNow = firstRun
	}
	suggested, err := p.ask(ctx, userID, material, limitNow)
	if err != nil {
		again := now.Add(retryAfter - week)
		release(&again)
		return 0, err
	}
	return p.keep(ctx, userID, suggested, items, limitNow)
}

// scope tells the model what it is reading: a first run goes through everything
// written so far, a later one only through the week.
func scope(limit int) string {
	if limit == firstRun {
		return "This is the first time: the material is everything they have written so " +
			"far, and the timeline is still empty. Look through all of it for the " +
			"things that happened to them, including ones mentioned only briefly."
	}
	return "The material is what they wrote since last time. Most weeks there is " +
		"nothing, and an empty list is the right answer then."
}

// defaultStages are the stages the app offers when writing a moment.
func defaultStages(language string) []string {
	if language == "en" {
		return []string{"Childhood", "School", "College", "First job", "Working", "Family"}
	}
	return []string{"Masa kecil", "Sekolah", "Kuliah", "Awal bekerja", "Bekerja", "Berkeluarga"}
}

type item struct {
	source string
	id     *string
}

// material is what the model reads, and the ids it may name.
func (p *Proposer) material(
	ctx context.Context,
	userID string,
	sources Sources,
	since, now time.Time,
	length int,
) (string, map[string]item, error) {
	var records []insight.SourceRecord
	repo := insight.NewRepository(p.db)
	if sources.Journals.used() {
		found, err := repo.EligibleJournals(ctx, userID, since, now.Add(24*time.Hour), journalLimit)
		if err != nil {
			return "", nil, err
		}
		records = append(records, found...)
	}
	if sources.Chats.used() {
		messages, err := repo.EligibleMessages(ctx, userID, since, now.Add(24*time.Hour), messageLimit)
		if err != nil {
			return "", nil, err
		}
		memories, err := repo.EligibleMemories(ctx, userID, memoryLimit)
		if err != nil {
			return "", nil, err
		}
		records = append(records, messages...)
		for _, memory := range memories {
			if !memory.Date.Before(since) {
				records = append(records, memory)
			}
		}
	}

	items := map[string]item{}
	var out strings.Builder
	add := func(source, id string, ref *string, date *time.Time, text string) {
		runes := []rune(strings.TrimSpace(text))
		// Writing that shows a risk is left alone.
		if len(runes) == 0 || safety.Assess(text).Level != safety.LevelNone {
			return
		}
		if len(runes) > length {
			runes = runes[:length]
		}
		when := ""
		if date != nil {
			when = date.Format("2006-01-02")
		}
		items[id] = item{source: source, id: ref}
		fmt.Fprintf(&out, "<item id=%q kind=%q date=%q>\n%s\n</item>\n",
			id, source, when, prompttext.Escape(string(runes)))
	}
	for _, record := range records {
		add(record.Type, record.ID, &record.ID, &record.Date, record.Content)
	}

	if sources.Habits.used() {
		var steps []struct {
			ID        string    `gorm:"column:id"`
			Text      string    `gorm:"column:text"`
			Note      *string   `gorm:"column:note"`
			UpdatedAt time.Time `gorm:"column:updated_at"`
		}
		if err := p.db.WithContext(ctx).Raw(
			`SELECT id, text, note, updated_at FROM steps
			 WHERE user_id = ? AND status = 'done' AND updated_at >= ?
			 ORDER BY updated_at DESC LIMIT ?`, userID, since, stepLimit,
		).Scan(&steps).Error; err != nil {
			return "", nil, fmt.Errorf("load finished steps: %w", err)
		}
		for _, step := range steps {
			text := "Finished something they set out to try: " + step.Text
			if step.Note != nil {
				text += " (" + *step.Note + ")"
			}
			add("step", step.ID, &step.ID, &step.UpdatedAt, text)
		}
		if p.trackers != nil {
			block, err := p.trackers.AIContext(ctx, userID)
			if err != nil {
				p.log.WarnContext(ctx, "timeline tracker context failed; leaving it out",
					slog.String("error", err.Error()))
			} else {
				add("habit", "habits", nil, &now, block)
			}
		}
	}
	return out.String(), items, nil
}

type suggestion struct {
	SourceID string `json:"source_id"`
	Year     int    `json:"year"`
	Title    string `json:"title"`
	Stage    string `json:"stage"`
}

func (p *Proposer) ask(ctx context.Context, userID, material string, limit int) ([]suggestion, error) {
	language, _, err := insight.NewRepository(p.db).Profile(ctx, userID)
	if err != nil {
		return nil, err
	}
	var already, stages []string
	db := p.db.WithContext(ctx)
	if err := db.Raw(
		`SELECT year || ' ' || title FROM life_moments WHERE user_id = ?
		 UNION SELECT year || ' ' || title FROM life_moment_suggestions WHERE user_id = ?
		 LIMIT 200`, userID, userID,
	).Scan(&already).Error; err != nil {
		return nil, fmt.Errorf("load known moments: %w", err)
	}
	if err := db.Raw(
		`SELECT DISTINCT stage FROM life_moments WHERE user_id = ? AND stage IS NOT NULL LIMIT 20`, userID,
	).Scan(&stages).Error; err != nil {
		return nil, fmt.Errorf("load stages: %w", err)
	}
	// An empty line has no stages yet, so offer the ones the app suggests.
	if len(stages) == 0 {
		stages = defaultStages(language)
	}
	prompt := "<already>\n" + prompttext.Escape(strings.Join(already, "\n")) + "\n</already>\n" +
		"<stages>\n" + prompttext.Escape(strings.Join(stages, "\n")) + "\n</stages>\n" +
		"<material>\n" + material + "</material>"

	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	started := time.Now()
	response, err := ai.GenerateWhole(ctx, p.llm, ai.GenerateRequest{
		Model: p.model,
		System: strings.NewReplacer("{{LANGUAGE}}", language, "{{LIMIT}}", strconv.Itoa(limit),
			"{{SCOPE}}", scope(limit)).Replace(prompts.TimelineProposalsV1),
		Messages:        []ai.Message{{Role: ai.RoleUser, Content: prompt}},
		Temperature:     0.2,
		MaxTokens:       4000,
		ReasoningEffort: "low",
	})
	if p.usage != nil {
		event := aiusage.Event{
			UserID:    userID,
			Operation: aiusage.OperationTimelineProposal,
			Provider:  p.provider,
			Model:     p.model,
			Latency:   time.Since(started),
			Success:   err == nil,
		}
		if response != nil {
			event.InputTokens = response.Usage.InputTokens
			event.OutputTokens = response.Usage.OutputTokens
		}
		if err != nil {
			event.ErrorCategory = ai.ErrorCategory(err)
		}
		p.usage.Record(context.WithoutCancel(ctx), event)
	}
	if err != nil {
		return nil, fmt.Errorf("ask for moments: %w", err)
	}
	return parseSuggestions(response.Content)
}

func parseSuggestions(content string) ([]suggestion, error) {
	start, end := strings.Index(content, "{"), strings.LastIndex(content, "}")
	if start < 0 || end < start {
		return nil, fmt.Errorf("%w: no JSON in the suggestions", ai.ErrInvalidResponse)
	}
	var out struct {
		Proposals []suggestion `json:"proposals"`
	}
	if err := json.Unmarshal([]byte(content[start:end+1]), &out); err != nil {
		return nil, fmt.Errorf("%w: %v", ai.ErrInvalidResponse, err)
	}
	return out.Proposals, nil
}

// keep adds the moments that name something that was read and pass the same
// rules as a moment typed by hand. One added before is never added again.
func (p *Proposer) keep(
	ctx context.Context,
	userID string,
	suggested []suggestion,
	items map[string]item,
	room int,
) (int, error) {
	moments := &Service{db: p.db, now: p.now}
	// Writing an earlier run already took a moment from is left alone, however
	// the model words it this time. One run may take several from one entry.
	var used []string
	if err := p.db.WithContext(ctx).Raw(
		`SELECT DISTINCT source_id FROM life_moment_suggestions WHERE user_id = ? AND source_id IS NOT NULL`,
		userID,
	).Scan(&used).Error; err != nil {
		return 0, fmt.Errorf("load used sources: %w", err)
	}
	added := 0
	for _, s := range suggested {
		if added >= room {
			break
		}
		from, known := items[s.SourceID]
		if !known || (from.id != nil && slices.Contains(used, *from.id)) {
			continue
		}
		moment, err := moments.clean(Input{Year: s.Year, Title: s.Title, Stage: &s.Stage})
		if err != nil || safety.Assess(moment.Title).Level != safety.LevelNone {
			continue
		}
		id, err := ids.New()
		if err != nil {
			return added, err
		}
		now := p.now().UTC()
		err = p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			fresh := tx.Exec(
				`INSERT INTO life_moment_suggestions (user_id, title, year, source_id, created_at)
				 SELECT ?, ?, ?, ?, ?
				 WHERE NOT EXISTS (SELECT 1 FROM life_moments WHERE user_id = ? AND lower(title) = lower(?))
				   AND (SELECT count(*) FROM life_moments WHERE user_id = ?) < ?
				 ON CONFLICT DO NOTHING`,
				userID, moment.Title, moment.Year, from.id, now, userID, moment.Title, userID, maxMoments,
			)
			if fresh.Error != nil || fresh.RowsAffected == 0 {
				return fresh.Error
			}
			if err := tx.Exec(
				`INSERT INTO life_moments
				   (id, user_id, year, title, stage, source, source_id, created_at, updated_at)
				 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				id, userID, moment.Year, moment.Title, moment.Stage, from.source, from.id, now, now,
			).Error; err != nil {
				return err
			}
			added++
			return nil
		})
		if err != nil {
			return added, fmt.Errorf("add moment: %w", err)
		}
	}
	return added, nil
}

func (p *Proposer) sources(ctx context.Context, userID string) (Sources, error) {
	choices := Choices{Journals: true, Chats: true}
	var saved []Choices
	if err := p.db.WithContext(ctx).Raw(
		`SELECT journals, chats, habits FROM life_moment_fill_settings WHERE user_id = ?`, userID,
	).Scan(&saved).Error; err != nil {
		return Sources{}, fmt.Errorf("load proposal sources: %w", err)
	}
	if len(saved) > 0 {
		choices = saved[0]
	}
	mode, err := p.privacy.AIContextMode(ctx, userID)
	if err != nil {
		return Sources{}, fmt.Errorf("load privacy preference: %w", err)
	}
	journals, chats := privacy.ContextPolicy(mode)
	habits, err := p.privacy.TrackerContextAllowed(ctx, userID)
	if err != nil {
		return Sources{}, fmt.Errorf("load tracker permission: %w", err)
	}
	return Sources{
		Journals: Source{On: choices.Journals, Allowed: journals},
		Chats:    Source{On: choices.Chats, Allowed: chats},
		Habits:   Source{On: choices.Habits, Allowed: habits},
	}, nil
}

func (s Source) used() bool { return s.On && s.Allowed }

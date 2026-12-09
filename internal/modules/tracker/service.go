package tracker

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/ridwanafazn/sela-server/internal/shared/apierrors"
	"github.com/ridwanafazn/sela-server/internal/shared/ids"
)

// CreateInput is a new tracker. ID is optional; a client that creates offline
// sends its own so a retry cannot make a second tracker.
type CreateInput struct {
	ID        *string
	Kind      string
	Name      *string
	Goal      string
	ShowDays  *bool
	StartedAt *time.Time
}

// UpdateInput is a partial update. An empty Name clears the name.
type UpdateInput struct {
	Name      *string
	Goal      *string
	ShowDays  *bool
	StartedAt *time.Time
	Archived  *bool
}

// EventInput is a new event. ID is optional, for the same reason as above.
type EventInput struct {
	ID         *string
	Kind       string
	OccurredAt *time.Time
	Note       *string
}

// Service applies tracker rules for the API.
type Service struct {
	repo *Repository
	gate ContextGate
	log  *slog.Logger
	now  func() time.Time
}

// NewService creates the tracker service.
func NewService(repo *Repository, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{repo: repo, log: log, now: time.Now}
}

func invalid(field, code, message string) *apierrors.Error {
	return apierrors.Validation("The request is invalid.", apierrors.Detail{
		Field: field, Code: code, Message: message,
	})
}

func notFound() *apierrors.Error { return apierrors.NotFound("The tracker was not found.") }

func eventNotFound() *apierrors.Error { return apierrors.NotFound("The event was not found.") }

// checkTime rejects times in the future or implausibly old.
func checkTime(field string, at, now time.Time) *apierrors.Error {
	if at.After(now.Add(futureSkew)) {
		return invalid(field, "IN_FUTURE", "This time is in the future.")
	}
	if at.Before(now.Add(-maxAge)) {
		return invalid(field, "TOO_OLD", "This time is too far in the past.")
	}
	return nil
}

// clientID returns the id the client chose, or a new one.
func clientID(raw *string) (string, *apierrors.Error) {
	if raw == nil || *raw == "" {
		id, err := ids.New()
		if err != nil {
			return "", apierrors.Internal()
		}
		return id, nil
	}
	if _, err := uuid.Parse(*raw); err != nil {
		return "", invalid("id", "INVALID_FORMAT", "The id must be a UUID.")
	}
	return *raw, nil
}

// Create stores a tracker. The second result is false when the client's id
// already existed for this user and that tracker was returned unchanged.
func (s *Service) Create(ctx context.Context, userID string, input CreateInput) (*View, bool, error) {
	now := s.now().UTC()
	if !trackerKinds[input.Kind] {
		return nil, false, invalid("kind", "INVALID_VALUE", "This kind is not supported.")
	}
	if input.Goal != GoalQuit && input.Goal != GoalReduce {
		return nil, false, invalid("goal", "INVALID_VALUE", "The goal must be quit or reduce.")
	}
	var name *string
	if input.Name != nil {
		cleaned, ok := cleanName(*input.Name)
		if !ok {
			return nil, false, invalid("name", "INVALID_VALUE", "The name must be at most 40 characters, without control characters.")
		}
		name = cleaned
	}
	if input.Kind == KindOther && name == nil {
		return nil, false, invalid("name", "REQUIRED", "Give this tracker a name.")
	}
	startedAt := now
	if input.StartedAt != nil {
		startedAt = input.StartedAt.UTC()
		if apiErr := checkTime("started_at", startedAt, now); apiErr != nil {
			return nil, false, apiErr
		}
	}
	showDays := true
	if input.ShowDays != nil {
		showDays = *input.ShowDays
	}
	id, apiErr := clientID(input.ID)
	if apiErr != nil {
		return nil, false, apiErr
	}

	// A retry finds what it already stored, even when the user is at the limit.
	if input.ID != nil && *input.ID != "" {
		existing, err := s.repo.Get(ctx, userID, id)
		if err == nil {
			view, err := s.view(ctx, userID, *existing, now)
			if err != nil {
				return nil, false, err
			}
			return view, false, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, false, err
		}
	}

	count, err := s.repo.Count(ctx, userID)
	if err != nil {
		return nil, false, err
	}
	if count >= maxTrackers {
		return nil, false, invalid("kind", "TOO_MANY", "You have reached the maximum number of trackers.")
	}

	tracker := &Tracker{
		ID: id, UserID: userID, Kind: input.Kind, Name: name, Goal: input.Goal,
		ShowDays: showDays, StartedAt: startedAt, CreatedAt: now, UpdatedAt: now,
	}
	created, err := s.repo.Create(ctx, tracker)
	if err != nil {
		return nil, false, err
	}
	if !created {
		existing, err := s.repo.Get(ctx, userID, id)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, false, apierrors.Conflict("This id is already used.")
		}
		if err != nil {
			return nil, false, err
		}
		tracker = existing
	}
	view, err := s.view(ctx, userID, *tracker, now)
	if err != nil {
		return nil, false, err
	}
	return view, created, nil
}

// List returns the user's trackers with their summaries.
func (s *Service) List(ctx context.Context, userID string, includeArchived bool) ([]View, error) {
	now := s.now().UTC()
	trackers, err := s.repo.List(ctx, userID, includeArchived)
	if err != nil {
		return nil, err
	}
	trackerIDs := make([]string, 0, len(trackers))
	for _, t := range trackers {
		trackerIDs = append(trackerIDs, t.ID)
	}
	boundaries, err := s.repo.Boundaries(ctx, userID, trackerIDs)
	if err != nil {
		return nil, err
	}
	totals, err := s.repo.Counts(ctx, userID, trackerIDs, now)
	if err != nil {
		return nil, err
	}
	views := make([]View, 0, len(trackers))
	for _, t := range trackers {
		views = append(views, newView(t, boundaries[t.ID], totals[t.ID], now))
	}
	return views, nil
}

// Get returns one tracker with its summary.
func (s *Service) Get(ctx context.Context, userID, id string) (*View, error) {
	tracker, err := s.repo.Get(ctx, userID, id)
	if err != nil {
		return nil, trackerError(err)
	}
	return s.view(ctx, userID, *tracker, s.now().UTC())
}

func (s *Service) view(ctx context.Context, userID string, t Tracker, now time.Time) (*View, error) {
	boundaries, err := s.repo.Boundaries(ctx, userID, []string{t.ID})
	if err != nil {
		return nil, err
	}
	totals, err := s.repo.Counts(ctx, userID, []string{t.ID}, now)
	if err != nil {
		return nil, err
	}
	view := newView(t, boundaries[t.ID], totals[t.ID], now)
	return &view, nil
}

// Update changes the editable fields of a tracker.
func (s *Service) Update(ctx context.Context, userID, id string, input UpdateInput) (*View, error) {
	now := s.now().UTC()
	tracker, err := s.repo.Get(ctx, userID, id)
	if err != nil {
		return nil, trackerError(err)
	}
	if input.Name != nil {
		name, ok := cleanName(*input.Name)
		if !ok {
			return nil, invalid("name", "INVALID_VALUE", "The name must be at most 40 characters, without control characters.")
		}
		tracker.Name = name
	}
	if tracker.Kind == KindOther && tracker.Name == nil {
		return nil, invalid("name", "REQUIRED", "Give this tracker a name.")
	}
	if input.Goal != nil {
		if *input.Goal != GoalQuit && *input.Goal != GoalReduce {
			return nil, invalid("goal", "INVALID_VALUE", "The goal must be quit or reduce.")
		}
		tracker.Goal = *input.Goal
	}
	if input.ShowDays != nil {
		tracker.ShowDays = *input.ShowDays
	}
	if input.StartedAt != nil {
		startedAt := input.StartedAt.UTC()
		if apiErr := checkTime("started_at", startedAt, now); apiErr != nil {
			return nil, apiErr
		}
		earliest, err := s.repo.EarliestEvent(ctx, id)
		if err != nil {
			return nil, err
		}
		if earliest != nil && earliest.Before(startedAt) {
			return nil, invalid("started_at", "AFTER_EVENT", "An event is logged before this time.")
		}
		tracker.StartedAt = startedAt
	}
	if input.Archived != nil {
		switch {
		case *input.Archived && tracker.ArchivedAt == nil:
			tracker.ArchivedAt = &now
		case !*input.Archived:
			tracker.ArchivedAt = nil
		}
	}
	tracker.UpdatedAt = now
	if err := s.repo.Save(ctx, tracker); err != nil {
		return nil, trackerError(err)
	}
	return s.view(ctx, userID, *tracker, now)
}

// Delete removes a tracker and its events for good.
func (s *Service) Delete(ctx context.Context, userID, id string) error {
	return trackerError(s.repo.Delete(ctx, userID, id))
}

// AddEvent logs an event. The second result is false when the client's id
// already existed on this tracker and that event was returned unchanged.
func (s *Service) AddEvent(ctx context.Context, userID, trackerID string, input EventInput) (*Event, bool, error) {
	now := s.now().UTC()
	tracker, err := s.repo.Get(ctx, userID, trackerID)
	if err != nil {
		return nil, false, trackerError(err)
	}
	if !eventKinds[input.Kind] {
		return nil, false, invalid("kind", "INVALID_VALUE", "This kind is not supported.")
	}
	occurredAt := now
	if input.OccurredAt != nil {
		occurredAt = input.OccurredAt.UTC()
		if apiErr := checkTime("occurred_at", occurredAt, now); apiErr != nil {
			return nil, false, apiErr
		}
	}
	if occurredAt.Before(tracker.StartedAt) {
		return nil, false, invalid("occurred_at", "BEFORE_START", "This is before the tracker began.")
	}
	var note *string
	if input.Note != nil {
		cleaned, ok := cleanNote(*input.Note)
		if !ok {
			return nil, false, invalid("note", "INVALID_VALUE", "The note must be at most 500 characters, without control characters.")
		}
		note = cleaned
	}
	id, apiErr := clientID(input.ID)
	if apiErr != nil {
		return nil, false, apiErr
	}

	event := &Event{
		ID: id, TrackerID: trackerID, Kind: input.Kind,
		OccurredAt: occurredAt, Note: note, CreatedAt: now,
	}
	created, err := s.repo.CreateEvent(ctx, event, userID)
	if err != nil {
		return nil, false, err
	}
	if !created {
		existing, err := s.repo.Event(ctx, userID, trackerID, id)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, false, apierrors.Conflict("This id is already used.")
		}
		if err != nil {
			return nil, false, err
		}
		event = existing
	}
	return event, created, nil
}

// Events lists a tracker's events, newest first.
func (s *Service) Events(ctx context.Context, userID, trackerID, before string, limit int) (*EventPage, error) {
	if _, err := s.repo.Get(ctx, userID, trackerID); err != nil {
		return nil, trackerError(err)
	}
	if limit < 1 || limit > maxPageSize {
		limit = defaultPageSize
	}
	var (
		beforeTime *time.Time
		beforeID   string
	)
	if before != "" {
		at, id, err := decodeCursor(before)
		if err != nil {
			return nil, invalid("before", "INVALID", "The cursor is invalid.")
		}
		beforeTime, beforeID = &at, id
	}
	events, err := s.repo.Events(ctx, trackerID, beforeTime, beforeID, limit+1)
	if err != nil {
		return nil, err
	}
	page := &EventPage{Items: events}
	if len(events) > limit {
		page.HasMore = true
		page.Items = events[:limit]
		last := page.Items[limit-1]
		cursor := encodeCursor(last.OccurredAt, last.ID)
		page.NextCursor = &cursor
	}
	if page.Items == nil {
		page.Items = []Event{}
	}
	return page, nil
}

// DeleteEvent removes one logged event.
func (s *Service) DeleteEvent(ctx context.Context, userID, trackerID, eventID string) error {
	if err := s.repo.DeleteEvent(ctx, userID, trackerID, eventID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return eventNotFound()
		}
		return err
	}
	return nil
}

func trackerError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, gorm.ErrRecordNotFound):
		return notFound()
	default:
		return err
	}
}

type cursorPayload struct {
	At string `json:"t"`
	ID string `json:"i"`
}

func encodeCursor(at time.Time, id string) string {
	payload, _ := json.Marshal(cursorPayload{At: at.UTC().Format(time.RFC3339Nano), ID: id})
	return base64.RawURLEncoding.EncodeToString(payload)
}

func decodeCursor(raw string) (time.Time, string, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return time.Time{}, "", errors.New("invalid cursor")
	}
	var payload cursorPayload
	if err := json.Unmarshal(decoded, &payload); err != nil {
		return time.Time{}, "", errors.New("invalid cursor")
	}
	at, err := time.Parse(time.RFC3339Nano, payload.At)
	if err != nil {
		return time.Time{}, "", errors.New("invalid cursor")
	}
	if _, err := uuid.Parse(payload.ID); err != nil {
		return time.Time{}, "", errors.New("invalid cursor")
	}
	return at, payload.ID, nil
}

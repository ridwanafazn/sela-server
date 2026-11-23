package journal

import (
	"context"
	"log/slog"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/platform/observability"
	"github.com/ridwanafazn/sela-server/internal/shared/queryexpand"
	"github.com/ridwanafazn/sela-server/internal/shared/requestid"
	"github.com/ridwanafazn/sela-server/internal/shared/textquery"
	"github.com/ridwanafazn/sela-server/internal/shared/timequery"
)

const (
	vectorWeight  = 0.55
	textWeight    = 0.35
	recencyWeight = 0.10
	minScore      = 0.25
)

// Candidate is a retrieval result from one search channel.
type Candidate struct {
	JournalID   string    `gorm:"column:journal_id"`
	Title       *string   `gorm:"column:title"`
	Content     string    `gorm:"column:content"`
	EntryDate   time.Time `gorm:"column:entry_date"`
	ChunkIndex  int       `gorm:"column:chunk_index"`
	StartOffset int       `gorm:"column:start_offset"`
	EndOffset   int       `gorm:"column:end_offset"`
	Score       float64   `gorm:"column:score"`
}

// FusionMode selects how full-text and vector channels are combined.
type FusionMode string

const (
	FusionWeighted FusionMode = "weighted"
	FusionRRF      FusionMode = "rrf"
)

// RetrievedJournal is a ranked journal with score breakdown and a bounded
// query-centered excerpt for prompt assembly.
type RetrievedJournal struct {
	JournalID    string
	Title        *string
	Content      string
	Excerpt      string
	EntryDate    time.Time
	Score        float64
	VectorScore  float64
	TextScore    float64
	RecencyScore float64
}

// RetrievalService performs hybrid FTS + pgvector retrieval.
type RetrievalService struct {
	repo            *Repository
	embeddings      ai.EmbeddingProvider
	model           string
	dimension       int
	chunkingVersion string
	minScore        float64
	minVectorScore  float64
	fusion          FusionMode
	queryPrefix     string
	excerpts        bool
	cache           *retrievalCache
	metrics         *observability.Registry
	log             *slog.Logger
	now             func() time.Time
}

// NewRetrievalService creates the retrieval service.
func NewRetrievalService(
	repo *Repository,
	embeddings ai.EmbeddingProvider,
	model string,
	dimension int,
	chunkingVersion string,
	log *slog.Logger,
) *RetrievalService {
	if dimension <= 0 {
		dimension = 768
	}
	if chunkingVersion == "" {
		chunkingVersion = DefaultChunkOptions().Version()
	}
	if log == nil {
		log = slog.Default()
	}
	return &RetrievalService{
		repo:            repo,
		embeddings:      embeddings,
		model:           model,
		dimension:       dimension,
		chunkingVersion: chunkingVersion,
		minScore:        minScore,
		fusion:          FusionWeighted,
		excerpts:        true,
		log:             log,
		now:             time.Now,
	}
}

// WithMinScore overrides the minimum hybrid score. It is used by evaluation
// harnesses to measure abstention trade-offs.
func (s *RetrievalService) WithMinScore(value float64) *RetrievalService {
	if value >= 0 && value <= 1 {
		s.minScore = value
	}
	return s
}

// WithMinVectorScore gates candidates by cosine similarity alone. Unlike the
// hybrid score, it is not inflated by lexical overlap or recency, so it is a
// better abstention signal for unanswerable questions.
func (s *RetrievalService) WithMinVectorScore(value float64) *RetrievalService {
	if value >= 0 && value <= 1 {
		s.minVectorScore = value
	}
	return s
}

// WithExcerpts enables or disables query-centered chunk excerpts. Disabling it
// is used by evaluation harnesses to compare chunk-level context with
// whole-journal context.
func (s *RetrievalService) WithExcerpts(enabled bool) *RetrievalService {
	s.excerpts = enabled
	return s
}

// WithFusion selects weighted score or reciprocal rank fusion.
func (s *RetrievalService) WithFusion(mode FusionMode) *RetrievalService {
	if mode == FusionWeighted || mode == FusionRRF {
		s.fusion = mode
	}
	return s
}

// WithQueryPrefix adds a task prefix to the query embedding.
func (s *RetrievalService) WithQueryPrefix(prefix string) *RetrievalService {
	s.queryPrefix = prefix
	return s
}

// WithMetrics enables retrieval metrics.
func (s *RetrievalService) WithMetrics(registry *observability.Registry) *RetrievalService {
	s.metrics = registry
	return s
}

// WithCache enables the process-local retrieval cache. A zero TTL disables it.
func (s *RetrievalService) WithCache(ttl time.Duration, maxEntries int) *RetrievalService {
	s.cache = newRetrievalCache(ttl, maxEntries)
	return s
}

// Retrieve returns the top ranked active journals for a query.
func (s *RetrievalService) Retrieve(ctx context.Context, userID, query string, limit int) ([]RetrievedJournal, error) {
	started := time.Now()
	query = strings.TrimSpace(query)
	if query == "" {
		return []RetrievedJournal{}, nil
	}
	if limit <= 0 {
		limit = 8
	}
	if limit > 20 {
		limit = 20
	}

	now := s.now().UTC()
	expandedQuery := queryexpand.Expand(query)
	dateRange := timequery.Parse(query, now, time.UTC)
	var dateFrom, dateTo *time.Time
	if dateRange.Matched {
		dateFrom = &dateRange.Start
		dateTo = &dateRange.End
	}

	cacheKey := retrievalCacheKey(userID, query, dateRange, limit)
	if s.cache != nil {
		if cached, ok := s.cache.get(cacheKey); ok {
			s.observeCache("hit")
			outcome := "success"
			if len(cached) == 0 {
				outcome = "empty"
			}
			if s.metrics != nil {
				s.metrics.ObserveHistogram("retrieval_duration_seconds", observability.Labels{"kind": "journal"}, time.Since(started).Seconds(), observability.RetrievalDurationBuckets)
				s.metrics.IncCounter("retrieval_requests_total", observability.Labels{"kind": "journal", "outcome": outcome}, 1)
				s.metrics.ObserveHistogram("retrieval_sources", observability.Labels{"kind": "journal"}, float64(len(cached)), observability.CountBuckets)
			}
			return cached, nil
		}
		s.observeCache("miss")
	}

	textCandidates, err := s.repo.TextCandidatesBetween(ctx, userID, buildTextQuery(expandedQuery), dateFrom, dateTo, 30)
	if err != nil {
		s.recordError("text")
		s.observeRetrieval(started, 0, 0, 0, 0, false, "error")
		return nil, err
	}

	vectorCandidates, vectorErr := s.vectorCandidates(ctx, userID, query, dateFrom, dateTo)
	if vectorErr != nil {
		s.recordError("vector")
		s.log.WarnContext(ctx, "vector retrieval unavailable; using text candidates only",
			slog.String("trace_id", requestid.From(ctx)),
			slog.String("error", vectorErr.Error()),
		)
	}

	dateCount := 0
	merged := make(map[string]*scoredCandidate, len(textCandidates)+len(vectorCandidates))
	if dateRange.Matched {
		dateCandidates, dateErr := s.repo.DateCandidates(ctx, userID, dateRange.Start, dateRange.End, 30)
		if dateErr != nil {
			s.recordError("date")
			s.log.WarnContext(ctx, "date retrieval unavailable; using text and vector candidates",
				slog.String("trace_id", requestid.From(ctx)),
				slog.String("error", dateErr.Error()),
			)
		}
		dateCount = len(dateCandidates)
		for _, candidate := range dateCandidates {
			merged[candidate.JournalID] = &scoredCandidate{candidate: candidate, text: 1, textRank: 1}
		}
	}
	for index, candidate := range textCandidates {
		existing, ok := merged[candidate.JournalID]
		if ok {
			if candidate.Score > existing.text {
				existing.text = candidate.Score
			}
			if existing.textRank == 0 {
				existing.textRank = index + 1
			}
			continue
		}
		merged[candidate.JournalID] = &scoredCandidate{candidate: candidate, text: candidate.Score, textRank: index + 1}
	}
	for index, candidate := range vectorCandidates {
		existing, ok := merged[candidate.JournalID]
		if ok {
			existing.vector = candidate.Score
			existing.vectorRank = index + 1
			existing.candidate.ChunkIndex = candidate.ChunkIndex
			existing.candidate.StartOffset = candidate.StartOffset
			existing.candidate.EndOffset = candidate.EndOffset
			continue
		}
		merged[candidate.JournalID] = &scoredCandidate{candidate: candidate, vector: candidate.Score, vectorRank: index + 1}
	}

	maxText := 0.0
	for _, item := range merged {
		if item.text > maxText {
			maxText = item.text
		}
	}

	results := make([]RetrievedJournal, 0, len(merged))
	for _, item := range merged {
		textNorm := 0.0
		if maxText > 0 {
			textNorm = item.text / maxText
		}
		if textNorm < 0 {
			textNorm = 0
		}
		if textNorm > 1 {
			textNorm = 1
		}

		days := now.Sub(item.candidate.EntryDate).Hours() / 24
		if days < 0 {
			days = 0
		}
		recency := math.Pow(0.5, days/90)

		score := vectorWeight*item.vector + textWeight*textNorm + recencyWeight*recency
		if s.fusion == FusionRRF {
			score = 0
			if item.textRank > 0 {
				score += 1 / (60 + float64(item.textRank))
			}
			if item.vectorRank > 0 {
				score += 1 / (60 + float64(item.vectorRank))
			}
			if score == 0 {
				continue
			}
		} else if score < s.minScore {
			continue
		}
		if s.minVectorScore > 0 && item.vector < s.minVectorScore {
			continue
		}

		excerpt := ""
		if s.excerpts {
			excerpt = BuildExcerpt(
				item.candidate.Content,
				item.candidate.StartOffset,
				item.candidate.EndOffset,
				query,
				DefaultExcerptTokens,
			)
		}
		results = append(results, RetrievedJournal{
			JournalID:    item.candidate.JournalID,
			Title:        item.candidate.Title,
			Content:      item.candidate.Content,
			Excerpt:      excerpt,
			EntryDate:    item.candidate.EntryDate,
			Score:        score,
			VectorScore:  item.vector,
			TextScore:    textNorm,
			RecencyScore: recency,
		})
	}

	sort.Slice(results, func(i, j int) bool {
		if results[i].Score != results[j].Score {
			return results[i].Score > results[j].Score
		}
		if !results[i].EntryDate.Equal(results[j].EntryDate) {
			return results[i].EntryDate.After(results[j].EntryDate)
		}
		return results[i].JournalID > results[j].JournalID
	})

	if len(results) > limit {
		results = results[:limit]
	}

	outcome := "success"
	if len(results) == 0 {
		outcome = "empty"
	}
	s.observeRetrieval(started, len(textCandidates), len(vectorCandidates), dateCount, len(results), dateRange.Matched, outcome)
	if s.cache != nil {
		s.cache.set(cacheKey, results)
		if s.metrics != nil {
			s.metrics.SetGauge("retrieval_cache_entries", observability.Labels{"kind": "journal"}, float64(s.cache.size()))
		}
	}

	s.log.DebugContext(ctx, "journal retrieval completed",
		slog.String("trace_id", requestid.From(ctx)),
		slog.Int("text_candidates", len(textCandidates)),
		slog.Int("vector_candidates", len(vectorCandidates)),
		slog.Int("date_candidates", dateCount),
		slog.Int("returned", len(results)),
		slog.Bool("temporal", dateRange.Matched),
		slog.String("date_range", dateRange.Label),
		slog.Int64("duration_ms", time.Since(started).Milliseconds()),
	)

	return results, nil
}

func (s *RetrievalService) observeCache(result string) {
	if s.metrics == nil {
		return
	}
	s.metrics.IncCounter("retrieval_cache_total", observability.Labels{
		"kind":   "journal",
		"result": result,
	}, 1)
}

func (s *RetrievalService) recordError(stage string) {
	if s.metrics == nil {
		return
	}
	s.metrics.IncCounter("retrieval_errors_total", observability.Labels{
		"kind":  "journal",
		"stage": stage,
	}, 1)
}

func (s *RetrievalService) observeRetrieval(
	started time.Time,
	textCandidates, vectorCandidates, dateCandidates, returned int,
	temporal bool,
	outcome string,
) {
	if s.metrics == nil {
		return
	}
	labels := observability.Labels{"kind": "journal"}
	s.metrics.ObserveHistogram("retrieval_duration_seconds", labels, time.Since(started).Seconds(), observability.RetrievalDurationBuckets)
	s.metrics.IncCounter("retrieval_requests_total", observability.Labels{"kind": "journal", "outcome": outcome}, 1)
	s.metrics.ObserveHistogram("retrieval_candidates", observability.Labels{"kind": "journal", "channel": "text"}, float64(textCandidates), observability.CountBuckets)
	s.metrics.ObserveHistogram("retrieval_candidates", observability.Labels{"kind": "journal", "channel": "vector"}, float64(vectorCandidates), observability.CountBuckets)
	s.metrics.ObserveHistogram("retrieval_candidates", observability.Labels{"kind": "journal", "channel": "date"}, float64(dateCandidates), observability.CountBuckets)
	s.metrics.ObserveHistogram("retrieval_sources", labels, float64(returned), observability.CountBuckets)
	if temporal {
		s.metrics.IncCounter("retrieval_temporal_total", labels, 1)
	}
}

type scoredCandidate struct {
	candidate  Candidate
	vector     float64
	text       float64
	vectorRank int
	textRank   int
}

func (s *RetrievalService) vectorCandidates(ctx context.Context, userID, query string, from, to *time.Time) ([]Candidate, error) {
	if s.embeddings == nil {
		return nil, nil
	}

	response, err := s.embeddings.Embed(ctx, ai.EmbeddingRequest{
		Model: s.model,
		Texts: []string{s.queryPrefix + query},
	})
	if err != nil {
		return nil, err
	}
	if len(response.Embeddings) != 1 {
		return nil, ai.ErrInvalidResponse
	}
	if len(response.Embeddings[0]) != s.dimension {
		return nil, ai.ErrDimensionMismatch
	}

	return s.repo.VectorCandidatesBetween(
		ctx,
		userID,
		vectorString(response.Embeddings[0]),
		s.model,
		s.chunkingVersion,
		from,
		to,
		30,
	)
}

// buildTextQuery converts a natural-language message into an OR tsquery so a
// single matching term can retrieve relevant journals.
func buildTextQuery(query string) string {
	return textquery.Query(query)
}

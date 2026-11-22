//go:build integration

package eval

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/ridwanafazn/sela-server/internal/modules/journal"
	"github.com/ridwanafazn/sela-server/test/integration/testdb"
)

const benchmarkEmbeddingModel = "bench-embedding-768"

type benchConfig struct {
	HeavyChunks int
	LightUsers  int
	LightChunks int
	HeavyQuery  int
	LightQuery  int
	Dimension   int
}

type benchChunk struct {
	ID     string
	Vector []float32
}

type benchUser struct {
	UserID    string
	JournalID string
	Chunks    []benchChunk
}

type benchQuery struct {
	UserID   string
	Vector   []float32
	Expected []string
}

type indexBenchmark struct {
	Name       string
	P50        time.Duration
	P95        time.Duration
	RecallAt10 float64
	PlanNode   string
	IndexSize  string
	BuildTime  time.Duration
}

func TestVectorIndexBenchmark(t *testing.T) {
	if os.Getenv("VECTOR_BENCH") != "1" {
		t.Skip("set VECTOR_BENCH=1 to run the vector index benchmark")
	}

	cfg := benchConfig{
		HeavyChunks: envIntDefault("VECTOR_BENCH_HEAVY_CHUNKS", 5000),
		LightUsers:  envIntDefault("VECTOR_BENCH_LIGHT_USERS", 100),
		LightChunks: envIntDefault("VECTOR_BENCH_LIGHT_CHUNKS", 50),
		HeavyQuery:  envIntDefault("VECTOR_BENCH_HEAVY_QUERIES", 20),
		LightQuery:  envIntDefault("VECTOR_BENCH_LIGHT_QUERIES", 10),
		Dimension:   768,
	}
	if cfg.LightUsers < 1 || cfg.LightChunks < 10 || cfg.HeavyChunks < 100 {
		t.Fatalf("invalid benchmark configuration: %+v", cfg)
	}

	db, _ := testdb.New(t)
	ctx := t.Context()
	seeded := seedVectorBenchmark(t, ctx, db.Gorm, cfg)
	queries := buildBenchQueries(t, seeded, cfg)

	if _, err := db.SQL.ExecContext(ctx, `DROP INDEX IF EXISTS bench_hnsw_idx`); err != nil {
		t.Fatalf("drop hnsw index: %v", err)
	}
	if _, err := db.SQL.ExecContext(ctx, `DROP INDEX IF EXISTS bench_ivfflat_idx`); err != nil {
		t.Fatalf("drop ivfflat index: %v", err)
	}
	if _, err := db.SQL.ExecContext(ctx, `DROP INDEX IF EXISTS journal_embeddings_embedding_hnsw_idx`); err != nil {
		t.Fatalf("drop production hnsw index: %v", err)
	}

	baseline := measureVectorIndex(t, ctx, db.SQL, seeded, queries, "baseline", "", 0, 0, "", 0, false)
	baselineWorkMem := measureVectorIndex(t, ctx, db.SQL, seeded, queries, "baseline+work_mem", "", 0, 0, "64MB", 0, false)
	hnsw := measureVectorIndex(t, ctx, db.SQL, seeded, queries, "hnsw", "hnsw", 0, 0, "", 40, false)
	hnswIterative := measureVectorIndex(t, ctx, db.SQL, seeded, queries, "hnsw+iterative", "hnsw", 0, 0, "64MB", 100, true)
	lists := int(math.Round(math.Sqrt(float64(seeded.TotalChunks))))
	if lists < 1 {
		lists = 1
	}
	ivfflat := measureVectorIndex(t, ctx, db.SQL, seeded, queries, "ivfflat", "ivfflat", lists, 10, "", 0, false)
	ivfflat20 := measureVectorIndex(t, ctx, db.SQL, seeded, queries, "ivfflat+probes20", "ivfflat", lists, 20, "64MB", 0, false)

	report := buildVectorBenchmarkReport(cfg, seeded, baseline, baselineWorkMem, hnsw, hnswIterative, ivfflat, ivfflat20)
	reportPath := filepath.Join("reports", "vector-index-benchmark.md")
	if err := os.MkdirAll(filepath.Dir(reportPath), 0o755); err != nil {
		t.Fatalf("create report directory: %v", err)
	}
	if err := os.WriteFile(reportPath, []byte(report), 0o644); err != nil {
		t.Fatalf("write benchmark report: %v", err)
	}
	t.Logf("report: %s", reportPath)
	t.Logf("baseline p50=%s p95=%s recall@10=%.3f plan=%s", baseline.P50, baseline.P95, baseline.RecallAt10, baseline.PlanNode)
	t.Logf("hnsw     p50=%s p95=%s recall@10=%.3f plan=%s size=%s build=%s", hnsw.P50, hnsw.P95, hnsw.RecallAt10, hnsw.PlanNode, hnsw.IndexSize, hnsw.BuildTime)
	t.Logf("ivfflat  p50=%s p95=%s recall@10=%.3f plan=%s size=%s build=%s", ivfflat.P50, ivfflat.P95, ivfflat.RecallAt10, ivfflat.PlanNode, ivfflat.IndexSize, ivfflat.BuildTime)
}

type seededVectorBench struct {
	Heavy       benchUser
	Light       benchUser
	TotalChunks int
	Chunking    string
}

func seedVectorBenchmark(t *testing.T, ctx context.Context, db *gorm.DB, cfg benchConfig) seededVectorBench {
	t.Helper()

	chunking := journal.DefaultChunkOptions().Version()
	now := time.Now().UTC()
	heavy := createBenchUser(t, ctx, db, cfg.HeavyChunks, cfg.Dimension, now)
	light := createBenchUser(t, ctx, db, cfg.LightChunks, cfg.Dimension, now)

	for index := 1; index < cfg.LightUsers; index++ {
		createBenchUser(t, ctx, db, cfg.LightChunks, cfg.Dimension, now)
	}

	total := cfg.HeavyChunks + cfg.LightUsers*cfg.LightChunks
	if err := db.WithContext(ctx).Exec(`ANALYZE journal_embeddings`).Error; err != nil {
		t.Fatalf("analyze benchmark table: %v", err)
	}
	return seededVectorBench{
		Heavy:       heavy,
		Light:       light,
		TotalChunks: total,
		Chunking:    chunking,
	}
}

func createBenchUser(t *testing.T, ctx context.Context, db *gorm.DB, chunks, dimension int, now time.Time) benchUser {
	t.Helper()

	userID := uuid.NewString()
	journalID := uuid.NewString()
	if err := db.WithContext(ctx).Exec(
		`INSERT INTO users (id, email, password_hash) VALUES (?, ?, ?)`,
		userID, "bench-"+userID+"@example.com", "bench",
	).Error; err != nil {
		t.Fatalf("insert benchmark user: %v", err)
	}
	if err := db.WithContext(ctx).Exec(
		`INSERT INTO journals
		 (id, user_id, title, content, entry_date, status, version)
		 VALUES (?, ?, ?, ?, CURRENT_DATE, 'active', 1)`,
		journalID, userID, "benchmark", "benchmark",
	).Error; err != nil {
		t.Fatalf("insert benchmark journal: %v", err)
	}

	chunking := journal.DefaultChunkOptions().Version()
	chunkRows := make([]benchChunk, 0, chunks)
	for index := 0; index < chunks; index++ {
		vector := randomVector(dimension, int64(index+1))
		chunkRows = append(chunkRows, benchChunk{
			ID:     uuid.NewString(),
			Vector: vector,
		})
	}

	const batchSize = 100
	for start := 0; start < len(chunkRows); start += batchSize {
		end := start + batchSize
		if end > len(chunkRows) {
			end = len(chunkRows)
		}
		var builder strings.Builder
		builder.WriteString(`INSERT INTO journal_embeddings
			(id, journal_id, user_id, chunk_index, start_offset, end_offset,
			 content_hash, embedding, embedding_model, journal_version,
			 chunking_version, created_at) VALUES `)
		args := make([]any, 0, (end-start)*12)
		for offset, chunk := range chunkRows[start:end] {
			if offset > 0 {
				builder.WriteByte(',')
			}
			builder.WriteString(`(?, ?, ?, ?, ?, ?, ?, ?::vector, ?, 1, ?, ?)`)
			args = append(args,
				chunk.ID,
				journalID,
				userID,
				start+offset,
				(start+offset)*20,
				(start+offset)*20+10,
				fmt.Sprintf("bench-%s-%d", journalID, start+offset),
				formatBenchVector(chunk.Vector),
				benchmarkEmbeddingModel,
				chunking,
				now,
			)
		}
		if err := db.WithContext(ctx).Exec(builder.String(), args...).Error; err != nil {
			t.Fatalf("insert benchmark chunks: %v", err)
		}
	}

	return benchUser{UserID: userID, JournalID: journalID, Chunks: chunkRows}
}

func buildBenchQueries(t *testing.T, seeded seededVectorBench, cfg benchConfig) []benchQuery {
	t.Helper()

	queries := make([]benchQuery, 0, cfg.HeavyQuery+cfg.LightQuery)
	for index := 0; index < cfg.HeavyQuery; index++ {
		queries = append(queries, makeBenchQuery(seeded.Heavy, int64(10000+index), cfg.Dimension))
	}
	for index := 0; index < cfg.LightQuery; index++ {
		queries = append(queries, makeBenchQuery(seeded.Light, int64(20000+index), cfg.Dimension))
	}
	return queries
}

func makeBenchQuery(user benchUser, seed int64, dimension int) benchQuery {
	queryVector := randomVector(dimension, seed)
	type scored struct {
		id    string
		score float64
	}
	scores := make([]scored, 0, len(user.Chunks))
	for _, chunk := range user.Chunks {
		scores = append(scores, scored{id: chunk.ID, score: cosine(queryVector, chunk.Vector)})
	}
	sort.Slice(scores, func(i, j int) bool {
		if scores[i].score != scores[j].score {
			return scores[i].score > scores[j].score
		}
		return scores[i].id < scores[j].id
	})
	expected := make([]string, 0, 10)
	for index := 0; index < len(scores) && index < 10; index++ {
		expected = append(expected, scores[index].id)
	}
	return benchQuery{UserID: user.UserID, Vector: queryVector, Expected: expected}
}

func measureVectorIndex(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
	seeded seededVectorBench,
	queries []benchQuery,
	name, indexType string,
	lists, probes int,
	workMem string,
	efSearch int,
	iterative bool,
) indexBenchmark {
	t.Helper()

	if _, err := db.ExecContext(ctx, `DROP INDEX IF EXISTS bench_hnsw_idx`); err != nil {
		t.Fatalf("drop bench hnsw: %v", err)
	}
	if _, err := db.ExecContext(ctx, `DROP INDEX IF EXISTS bench_ivfflat_idx`); err != nil {
		t.Fatalf("drop bench ivfflat: %v", err)
	}

	benchmark := indexBenchmark{Name: name}
	switch indexType {
	case "hnsw":
		started := time.Now()
		if _, err := db.ExecContext(ctx,
			`CREATE INDEX bench_hnsw_idx ON journal_embeddings
			 USING hnsw (embedding vector_cosine_ops)
			 WITH (m = 16, ef_construction = 64)`,
		); err != nil {
			t.Fatalf("create hnsw index: %v", err)
		}
		benchmark.BuildTime = time.Since(started)
		if _, err := db.ExecContext(ctx, `ANALYZE journal_embeddings`); err != nil {
			t.Fatalf("analyze hnsw: %v", err)
		}
	case "ivfflat":
		if lists <= 0 {
			lists = 100
		}
		started := time.Now()
		if _, err := db.ExecContext(ctx,
			fmt.Sprintf(`CREATE INDEX bench_ivfflat_idx ON journal_embeddings
			 USING ivfflat (embedding vector_cosine_ops)
			 WITH (lists = %d)`, lists),
		); err != nil {
			t.Fatalf("create ivfflat index: %v", err)
		}
		benchmark.BuildTime = time.Since(started)
		if _, err := db.ExecContext(ctx, `ANALYZE journal_embeddings`); err != nil {
			t.Fatalf("analyze ivfflat: %v", err)
		}
	}

	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatalf("open benchmark connection: %v", err)
	}
	defer func() { _ = conn.Close() }()

	if workMem != "" {
		if _, err := conn.ExecContext(ctx, fmt.Sprintf(`SET work_mem = '%s'`, workMem)); err != nil {
			t.Fatalf("set work_mem: %v", err)
		}
	}
	if indexType == "hnsw" {
		if _, err := conn.ExecContext(ctx, fmt.Sprintf(`SET hnsw.ef_search = %d`, efSearch)); err != nil {
			t.Fatalf("set hnsw.ef_search: %v", err)
		}
		if iterative {
			if _, err := conn.ExecContext(ctx, `SET hnsw.iterative_scan = relaxed_order`); err != nil {
				t.Fatalf("set hnsw.iterative_scan: %v", err)
			}
		}
	}
	if indexType == "ivfflat" {
		if _, err := conn.ExecContext(ctx, fmt.Sprintf(`SET ivfflat.probes = %d`, probes)); err != nil {
			t.Fatalf("set ivfflat.probes: %v", err)
		}
	}

	var latencies []time.Duration
	var recallTotal float64
	for _, query := range queries {
		started := time.Now()
		rows, err := conn.QueryContext(ctx, vectorBenchmarkQuery, formatBenchVector(query.Vector), query.UserID)
		if err != nil {
			t.Fatalf("run %s benchmark query: %v", name, err)
		}
		ids := make([]string, 0, 10)
		for rows.Next() {
			var id string
			var score float64
			if err := rows.Scan(&id, &score); err != nil {
				_ = rows.Close()
				t.Fatalf("scan %s benchmark query: %v", name, err)
			}
			if len(ids) < 10 {
				ids = append(ids, id)
			}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			t.Fatalf("iterate %s benchmark query: %v", name, err)
		}
		_ = rows.Close()
		latencies = append(latencies, time.Since(started))
		recallTotal += recallAtK(ids, query.Expected, 10)
	}
	benchmark.P50 = percentileDuration(latencies, 0.50)
	benchmark.P95 = percentileDuration(latencies, 0.95)
	if len(queries) > 0 {
		benchmark.RecallAt10 = recallTotal / float64(len(queries))
	}

	planQuery := vectorBenchmarkQuery
	var planJSON []byte
	if err := conn.QueryRowContext(ctx,
		"EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) "+planQuery,
		formatBenchVector(queries[0].Vector), queries[0].UserID,
	).Scan(&planJSON); err != nil {
		t.Fatalf("explain %s benchmark query: %v", name, err)
	}
	benchmark.PlanNode = planNode(planJSON)

	indexName := "bench_hnsw_idx"
	if indexType == "ivfflat" {
		indexName = "bench_ivfflat_idx"
	}
	if indexType != "" {
		var size string
		if err := conn.QueryRowContext(ctx,
			`SELECT pg_size_pretty(pg_relation_size($1))`, indexName,
		).Scan(&size); err != nil {
			t.Fatalf("read index size: %v", err)
		}
		benchmark.IndexSize = size
	}

	if indexType == "hnsw" {
		if _, err := db.ExecContext(ctx, `DROP INDEX IF EXISTS bench_hnsw_idx`); err != nil {
			t.Fatalf("drop hnsw after benchmark: %v", err)
		}
	}
	if indexType == "ivfflat" {
		if _, err := db.ExecContext(ctx, `DROP INDEX IF EXISTS bench_ivfflat_idx`); err != nil {
			t.Fatalf("drop ivfflat after benchmark: %v", err)
		}
	}
	return benchmark
}

var vectorBenchmarkQuery = `SELECT je.id::text, 1 - (je.embedding <=> $1::vector) AS score
FROM journal_embeddings je
JOIN journals j ON j.id = je.journal_id
WHERE je.user_id = $2::uuid AND j.user_id = $2::uuid
  AND je.embedding_model = '` + benchmarkEmbeddingModel + `'
  AND je.journal_version = j.version
  AND je.chunking_version = '` + journal.DefaultChunkOptions().Version() + `'
  AND j.status = 'active' AND j.deleted_at IS NULL
ORDER BY je.embedding <=> $1::vector
LIMIT 30`

func randomVector(dimension int, seed int64) []float32 {
	source := rand.New(rand.NewSource(seed))
	values := make([]float32, dimension)
	var sumSquares float64
	for index := range values {
		value := source.NormFloat64()
		values[index] = float32(math.Round(value*1000) / 1000)
		sumSquares += float64(values[index] * values[index])
	}
	norm := math.Sqrt(sumSquares)
	if norm > 0 {
		for index := range values {
			values[index] = float32(math.Round(float64(values[index])/norm*1000) / 1000)
		}
	}
	return values
}

func formatBenchVector(values []float32) string {
	var builder strings.Builder
	builder.WriteByte('[')
	for index, value := range values {
		if index > 0 {
			builder.WriteByte(',')
		}
		builder.WriteString(strconv.FormatFloat(float64(value), 'f', 3, 32))
	}
	builder.WriteByte(']')
	return builder.String()
}

func cosine(left, right []float32) float64 {
	var dot, leftNorm, rightNorm float64
	for index := range left {
		dot += float64(left[index]) * float64(right[index])
		leftNorm += float64(left[index]) * float64(left[index])
		rightNorm += float64(right[index]) * float64(right[index])
	}
	if leftNorm == 0 || rightNorm == 0 {
		return 0
	}
	return dot / (math.Sqrt(leftNorm) * math.Sqrt(rightNorm))
}

func planNode(raw []byte) string {
	var plans []struct {
		Plan map[string]any `json:"Plan"`
	}
	if err := json.Unmarshal(raw, &plans); err != nil || len(plans) == 0 {
		return "unknown"
	}
	return firstPlanNode(plans[0].Plan)
}

func firstPlanNode(node map[string]any) string {
	if node == nil {
		return "unknown"
	}
	nodeType, _ := node["Node Type"].(string)
	switch nodeType {
	case "Index Scan", "Seq Scan", "Bitmap Heap Scan", "Index Only Scan":
		return nodeType
	}
	if children, ok := node["Plans"].([]any); ok {
		for _, child := range children {
			if childMap, ok := child.(map[string]any); ok {
				if found := firstPlanNode(childMap); found != "unknown" {
					return found
				}
			}
		}
	}
	return nodeType
}

func buildVectorBenchmarkReport(
	cfg benchConfig,
	seeded seededVectorBench,
	baseline, baselineWorkMem, hnsw, hnswIterative, ivfflat, ivfflat20 indexBenchmark,
) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "# Vector Index Benchmark\n\n")
	fmt.Fprintf(&builder, "Generated: %s\n\n", time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&builder, "- Heavy user chunks: %d\n", cfg.HeavyChunks)
	fmt.Fprintf(&builder, "- Light users: %d x %d chunks\n", cfg.LightUsers, cfg.LightChunks)
	fmt.Fprintf(&builder, "- Total chunks: %d\n", seeded.TotalChunks)
	fmt.Fprintf(&builder, "- Dimension: %d\n", cfg.Dimension)
	fmt.Fprintf(&builder, "- Heavy queries: %d\n", cfg.HeavyQuery)
	fmt.Fprintf(&builder, "- Light queries: %d\n", cfg.LightQuery)
	fmt.Fprintf(&builder, "- Embedding model: `%s`\n\n", benchmarkEmbeddingModel)

	fmt.Fprintf(&builder, "## Results\n\n")
	fmt.Fprintf(&builder, "| Index | p50 | p95 | Recall@10 | Plan | Index size | Build time |\n")
	fmt.Fprintf(&builder, "|---|---:|---:|---:|---|---:|---:|\n")
	for _, item := range []indexBenchmark{
		baseline,
		baselineWorkMem,
		hnsw,
		hnswIterative,
		ivfflat,
		ivfflat20,
	} {
		fmt.Fprintf(&builder, "| %s | %s | %s | %.3f | %s | %s | %s |\n",
			item.Name,
			item.P50.Round(time.Microsecond),
			item.P95.Round(time.Microsecond),
			item.RecallAt10,
			item.PlanNode,
			item.IndexSize,
			item.BuildTime.Round(time.Millisecond),
		)
	}
	fmt.Fprintf(&builder, "\n")

	fmt.Fprintf(&builder, "## Notes\n\n")
	fmt.Fprintf(&builder, "- Baseline uses the existing B-tree indexes, including `(user_id, embedding_model, journal_version)`.\n")
	fmt.Fprintf(&builder, "- `baseline+work_mem` uses `work_mem=64MB` without a vector index.\n")
	fmt.Fprintf(&builder, "- HNSW uses `m=16`, `ef_construction=64`, and `hnsw.ef_search=40`.\n")
	fmt.Fprintf(&builder, "- `hnsw+iterative` uses `work_mem=64MB`, `hnsw.ef_search=100`, and `hnsw.iterative_scan=relaxed_order`.\n")
	fmt.Fprintf(&builder, "- IVFFlat uses `lists=%d` with `probes=10` and `probes=20` variants.\n", int(math.Round(math.Sqrt(float64(seeded.TotalChunks)))))
	fmt.Fprintf(&builder, "- Query filter includes `user_id`, `embedding_model`, `journal_version`, and `chunking_version`.\n")
	fmt.Fprintf(&builder, "- Recall@10 is measured against exact top-10 cosine neighbors computed from the seeded vectors.\n")
	fmt.Fprintf(&builder, "- This is a synthetic benchmark; validate on staging data before production rollout.\n")
	return builder.String()
}

func envIntDefault(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

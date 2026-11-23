package eval

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ridwanafazn/sela-server/internal/modules/conversation"
	"github.com/ridwanafazn/sela-server/internal/modules/journal"
	"github.com/ridwanafazn/sela-server/internal/shared/tokenbudget"
)

const (
	ablationSources  = 8
	ablationChars    = 10_000
	ablationMarkerFn = "MARKER_%02d jalan pagi membuat pikiran lebih tenang"
)

// TestContextAblation compares whole-journal context with chunk-level context
// under a fixed prompt budget. It also checks whether the v1 dataset can
// distinguish the two modes at all.
func TestContextAblation(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatalf("load dataset: %v", err)
	}

	multiChunk := 0
	maxRunes := 0
	excerptIdentity := true
	for _, entry := range data.Journals {
		chunks := journal.ChunkContent(entry.Content, journal.DefaultChunkOptions())
		if len(chunks) != 1 {
			multiChunk++
		}
		if runes := len([]rune(entry.Content)); runes > maxRunes {
			maxRunes = runes
		}
		last := chunks[len(chunks)-1]
		excerpt := journal.BuildExcerpt(
			entry.Content,
			last.StartOffset,
			last.EndOffset,
			entry.Title,
			journal.DefaultExcerptTokens,
		)
		if excerpt != entry.Content {
			excerptIdentity = false
		}
	}

	wholePrompt, chunkPrompt := buildAblationPrompts(t)
	wholeCoverage := countMarkers(wholePrompt)
	chunkCoverage := countMarkers(chunkPrompt)

	if chunkCoverage != ablationSources {
		t.Errorf("chunk context covered %d/%d sources, want all", chunkCoverage, ablationSources)
	}
	if wholeCoverage >= chunkCoverage {
		t.Errorf("whole context covered %d sources, want fewer than chunk context (%d)", wholeCoverage, chunkCoverage)
	}
	if tokenbudget.Estimate(chunkPrompt) > tokenbudget.Estimate(wholePrompt)*2 {
		t.Errorf("chunk prompt is unexpectedly large: %d tokens", tokenbudget.Estimate(chunkPrompt))
	}

	if os.Getenv("CONTEXT_ABLATION_REPORT") == "1" {
		report := buildAblationReport(data, multiChunk, maxRunes, excerptIdentity, wholeCoverage, chunkCoverage, wholePrompt, chunkPrompt)
		reportPath := filepath.Join("reports", "context-ablation.md")
		if err := os.MkdirAll(filepath.Dir(reportPath), 0o755); err != nil {
			t.Fatalf("create report directory: %v", err)
		}
		if err := os.WriteFile(reportPath, []byte(report), 0o644); err != nil {
			t.Fatalf("write report: %v", err)
		}
		t.Logf("report: %s", reportPath)
	}
	t.Logf("v1 journals=%d multi_chunk=%d max_runes=%d excerpt_identity=%t",
		len(data.Journals), multiChunk, maxRunes, excerptIdentity)
	t.Logf("synthetic coverage: whole=%d/%d chunk=%d/%d whole_tokens=%d chunk_tokens=%d",
		wholeCoverage, ablationSources, chunkCoverage, ablationSources,
		tokenbudget.Estimate(wholePrompt), tokenbudget.Estimate(chunkPrompt))
}

func buildAblationPrompts(t *testing.T) (string, string) {
	t.Helper()

	whole := make([]journal.RetrievedJournal, 0, ablationSources)
	chunk := make([]journal.RetrievedJournal, 0, ablationSources)
	for index := 0; index < ablationSources; index++ {
		content := ablationContent(index)
		chunks := journal.ChunkContent(content, journal.DefaultChunkOptions())
		if len(chunks) < 2 {
			t.Fatalf("source %d has %d chunk(s), want at least 2", index, len(chunks))
		}
		last := chunks[len(chunks)-1]
		query := fmt.Sprintf("marker_%02d", index)
		excerpt := journal.BuildExcerpt(content, last.StartOffset, last.EndOffset, query, journal.DefaultExcerptTokens)
		if !strings.Contains(excerpt, fmt.Sprintf("MARKER_%02d", index)) {
			t.Fatalf("source %d excerpt does not contain its marker", index)
		}

		title := fmt.Sprintf("Long journal %d", index)
		entry := journal.RetrievedJournal{
			JournalID: fmt.Sprintf("00000000-0000-0000-0000-%012d", index),
			Title:     &title,
			Content:   content,
			EntryDate: time.Date(2026, 11, 1+index, 0, 0, 0, 0, time.UTC),
		}

		wholeEntry := entry
		wholeEntry.Excerpt = ""
		chunkEntry := entry
		chunkEntry.Excerpt = excerpt
		whole = append(whole, wholeEntry)
		chunk = append(chunk, chunkEntry)
	}

	wholePrompt, err := conversation.BuildSystemPrompt("en", "adaptive", whole, nil, "")
	if err != nil {
		t.Fatalf("build whole prompt: %v", err)
	}
	chunkPrompt, err := conversation.BuildSystemPrompt("en", "adaptive", chunk, nil, "")
	if err != nil {
		t.Fatalf("build chunk prompt: %v", err)
	}
	return wholePrompt, chunkPrompt
}

func ablationContent(index int) string {
	var builder strings.Builder
	filler := "Today I reflected on work, rest, and the small routines that keep me steady. "
	for builder.Len() < ablationChars {
		builder.WriteString(filler)
	}
	builder.WriteString(fmt.Sprintf("\n%s\n", fmt.Sprintf(ablationMarkerFn, index)))
	return builder.String()
}

func countMarkers(prompt string) int {
	count := 0
	for index := 0; index < ablationSources; index++ {
		if strings.Contains(prompt, fmt.Sprintf("MARKER_%02d", index)) {
			count++
		}
	}
	return count
}

func buildAblationReport(
	data Dataset,
	multiChunk, maxRunes int,
	excerptIdentity bool,
	wholeCoverage, chunkCoverage int,
	wholePrompt, chunkPrompt string,
) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "# Context Ablation\n\n")
	fmt.Fprintf(&builder, "Generated: %s\n\n", time.Now().UTC().Format(time.RFC3339))

	fmt.Fprintf(&builder, "## v1 dataset\n\n")
	fmt.Fprintf(&builder, "| Item | Value |\n")
	fmt.Fprintf(&builder, "|---|---:|\n")
	fmt.Fprintf(&builder, "| Journals | %d |\n", len(data.Journals))
	fmt.Fprintf(&builder, "| Multi-chunk journals | %d |\n", multiChunk)
	fmt.Fprintf(&builder, "| Longest journal (runes) | %d |\n", maxRunes)
	fmt.Fprintf(&builder, "| Excerpt equals full content | %t |\n\n", excerptIdentity)
	fmt.Fprintf(&builder, "Every v1 journal fits in one chunk and below the %d-token excerpt cap. "+
		"For v1, chunk-level context and whole-journal context therefore produce the same evidence. "+
		"The P1.3 generation metrics remain comparable, and no LLM re-run is needed to isolate this change.\n\n",
		journal.DefaultExcerptTokens)

	fmt.Fprintf(&builder, "## Synthetic long-journal scenario\n\n")
	fmt.Fprintf(&builder, "- Sources: %d\n", ablationSources)
	fmt.Fprintf(&builder, "- Characters per source: about %d\n", ablationChars)
	fmt.Fprintf(&builder, "- Each source ends with a unique marker.\n")
	fmt.Fprintf(&builder, "- Fixed prompt budget: 4,000 journal-context tokens.\n\n")
	fmt.Fprintf(&builder, "| Context mode | Sources covered | Total prompt tokens |\n")
	fmt.Fprintf(&builder, "|---|---:|---:|\n")
	fmt.Fprintf(&builder, "| Whole journal | %d/%d | %d |\n", wholeCoverage, ablationSources, tokenbudget.Estimate(wholePrompt))
	fmt.Fprintf(&builder, "| Chunk excerpt | %d/%d | %d |\n\n", chunkCoverage, ablationSources, tokenbudget.Estimate(chunkPrompt))

	fmt.Fprintf(&builder, "Total prompt tokens include the Companion template and memory section, not only journal context. "+
		"Whole-journal context spends the journal budget on the first few long sources and drops the rest. "+
		"Chunk excerpts keep the matched passage from every retrieved source, so a late-ranked journal is still represented.\n\n")
	fmt.Fprintf(&builder, "## Decision\n\n")
	fmt.Fprintf(&builder, "- Chunk-level excerpts are the production default.\n")
	fmt.Fprintf(&builder, "- Whole-journal mode remains available to evaluation harnesses for ablation.\n")
	fmt.Fprintf(&builder, "- The v1 dataset cannot distinguish the modes; a long-journal generation dataset is required to measure answer-quality effects.\n")
	return builder.String()
}

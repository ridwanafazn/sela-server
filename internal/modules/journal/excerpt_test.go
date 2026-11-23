package journal

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ridwanafazn/sela-server/internal/shared/tokenbudget"
)

func TestBuildExcerptUsesChunkAndQueryWindow(t *testing.T) {
	content := strings.Repeat("alpha beta gamma. ", 400) +
		"Marker penting: saya merasa lebih tenang setelah jalan pagi."
	chunks := ChunkContent(content, DefaultChunkOptions())
	if len(chunks) < 2 {
		t.Fatalf("chunks = %d, want at least 2", len(chunks))
	}
	last := chunks[len(chunks)-1]

	excerpt := BuildExcerpt(content, last.StartOffset, last.EndOffset, "jalan pagi", DefaultExcerptTokens)
	if !strings.Contains(excerpt, "jalan pagi") {
		t.Errorf("excerpt is missing the matched phrase: %q", excerpt)
	}
	if tokenbudget.Estimate(excerpt) > DefaultExcerptTokens {
		t.Errorf("excerpt tokens = %d, want <= %d", tokenbudget.Estimate(excerpt), DefaultExcerptTokens)
	}
	if !utf8.ValidString(excerpt) {
		t.Error("excerpt is not valid UTF-8")
	}
}

func TestBuildExcerptHandlesMultibyteOffsets(t *testing.T) {
	content := strings.Repeat("éngat tidur ", 1200) + "penanda khusus tidur"
	chunks := ChunkContent(content, DefaultChunkOptions())
	last := chunks[len(chunks)-1]

	excerpt := BuildExcerpt(content, last.StartOffset, last.EndOffset, "penanda khusus", DefaultExcerptTokens)
	if !strings.Contains(excerpt, "penanda khusus") {
		t.Errorf("excerpt is missing the marker: %q", excerpt)
	}
	if !utf8.ValidString(excerpt) {
		t.Error("excerpt is not valid UTF-8")
	}
}

func TestBuildExcerptFallsBackForInvalidOffsets(t *testing.T) {
	content := "A short entry about sleep and work."
	excerpt := BuildExcerpt(content, -1, 9999, "sleep", DefaultExcerptTokens)
	if !strings.Contains(excerpt, "sleep") {
		t.Errorf("excerpt = %q", excerpt)
	}
}

func TestBuildExcerptCapsTokens(t *testing.T) {
	content := strings.Repeat("panjang ", 3000)
	excerpt := BuildExcerpt(content, 0, len(content), "tidak-ada", 30)
	if tokenbudget.Estimate(excerpt) > 30 {
		t.Errorf("excerpt tokens = %d, want <= 30", tokenbudget.Estimate(excerpt))
	}
}

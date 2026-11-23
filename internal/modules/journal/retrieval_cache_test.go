package journal

import (
	"strings"
	"testing"
	"time"

	"github.com/ridwanafazn/sela-server/internal/shared/timequery"
)

func TestRetrievalCacheKeyIsScopedAndHashed(t *testing.T) {
	base := retrievalCacheKey("user-a", "sleep  work", timequery.Range{}, 8)
	same := retrievalCacheKey("user-a", "sleep work", timequery.Range{}, 8)
	otherUser := retrievalCacheKey("user-b", "sleep work", timequery.Range{}, 8)
	otherLimit := retrievalCacheKey("user-a", "sleep work", timequery.Range{}, 5)
	if base != same {
		t.Error("normalized queries should share a key")
	}
	if base == otherUser || base == otherLimit {
		t.Error("cache key did not include user or limit")
	}
	if strings.Contains(base, "user-a") || strings.Contains(base, "sleep") {
		t.Errorf("cache key contains raw personal data: %s", base)
	}
}

func TestRetrievalCacheExpiresAndBounds(t *testing.T) {
	now := time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC)
	cache := newRetrievalCache(time.Minute, 2)
	cache.now = func() time.Time { return now }

	cache.set("one", []RetrievedJournal{{JournalID: "j1"}})
	if results, ok := cache.get("one"); !ok || len(results) != 1 {
		t.Fatalf("cache miss for fresh entry: %v %t", results, ok)
	}

	now = now.Add(time.Minute + time.Second)
	if _, ok := cache.get("one"); ok {
		t.Fatal("expired cache entry was returned")
	}

	cache.set("one", nil)
	cache.set("two", nil)
	cache.set("three", nil)
	if got := cache.size(); got > 2 {
		t.Fatalf("cache size = %d, want at most 2", got)
	}
}

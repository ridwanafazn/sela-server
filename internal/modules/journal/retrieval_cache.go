package journal

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ridwanafazn/sela-server/internal/shared/timequery"
)

type retrievalCacheEntry struct {
	expires time.Time
	results []RetrievedJournal
}

type retrievalCache struct {
	mu         sync.Mutex
	entries    map[string]retrievalCacheEntry
	ttl        time.Duration
	maxEntries int
	now        func() time.Time
}

func newRetrievalCache(ttl time.Duration, maxEntries int) *retrievalCache {
	if ttl <= 0 {
		return nil
	}
	if maxEntries <= 0 {
		maxEntries = 1000
	}
	return &retrievalCache{
		entries:    make(map[string]retrievalCacheEntry),
		ttl:        ttl,
		maxEntries: maxEntries,
		now:        time.Now,
	}
}

func retrievalCacheKey(userID, query string, dateRange timequery.Range, limit int) string {
	normalized := strings.ToLower(strings.Join(strings.Fields(query), " "))
	value := userID + "\n" + normalized + "\n" + dateRange.Label + "\n" +
		dateRange.Start.Format(time.RFC3339) + "\n" +
		dateRange.End.Format(time.RFC3339) + "\n" +
		strconv.Itoa(limit)
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func (c *retrievalCache) get(key string) ([]RetrievedJournal, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	if c.now().After(entry.expires) {
		delete(c.entries, key)
		return nil, false
	}
	results := make([]RetrievedJournal, len(entry.results))
	copy(results, entry.results)
	return results, true
}

func (c *retrievalCache) set(key string, results []RetrievedJournal) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) >= c.maxEntries {
		// The cache is process-local and bounded. Clear expired entries first;
		// if still full, drop one arbitrary entry to preserve the bound.
		now := c.now()
		for candidate, entry := range c.entries {
			if now.After(entry.expires) {
				delete(c.entries, candidate)
			}
		}
		if len(c.entries) >= c.maxEntries {
			for candidate := range c.entries {
				delete(c.entries, candidate)
				break
			}
		}
	}
	values := make([]RetrievedJournal, len(results))
	copy(values, results)
	c.entries[key] = retrievalCacheEntry{
		expires: c.now().Add(c.ttl),
		results: values,
	}
}

func (c *retrievalCache) size() int {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}

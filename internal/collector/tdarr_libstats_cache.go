package collector

import (
	"sync"
	"time"
)

// libStatsCache optionally reuses each library's stats for a fixed time, so that Tdarr
// versions which recalculate them on every request (before 3.05.00) aren't asked on
// every scrape. It is off unless library_stats_cache_seconds is set.
//
// Entries expire by age only. Don't reuse them based on the global totals: library stats
// can lag behind those, see docs/metrics-internals.md.
type libStatsCache struct {
	// maxAge is how long an entry may be reused; 0 turns the cache off.
	maxAge time.Duration

	mu      sync.Mutex
	entries map[string]libStatsEntry
}

type libStatsEntry struct {
	stats *TdarrPieStats
	// requestedAt is when the request started, so a slow response counts towards its age.
	requestedAt time.Time
}

func newLibStatsCache(maxAge time.Duration) *libStatsCache {
	return &libStatsCache{maxAge: maxAge, entries: make(map[string]libStatsEntry)}
}

// get returns lib's stats if they are still young enough to reuse. The name comes from
// lib, not from the saved stats, so a renamed library shows its new name right away. A
// library without a name is never reused, so that getLibStats reports it.
func (c *libStatsCache) get(lib TdarrLibraryInfo) (*TdarrPieStats, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[lib.LibraryId]
	if !ok || lib.Name == "" || time.Since(entry.requestedAt) >= c.maxAge {
		return nil, false
	}
	stats := *entry.stats
	stats.libraryName = lib.Name
	return &stats, true
}

// put saves stats unless the cache is off or a newer request was already saved by an
// overlapping scrape. The saved stats must not be modified afterwards.
func (c *libStatsCache) put(stats *TdarrPieStats, requestedAt time.Time) {
	if c.maxAge <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if old, ok := c.entries[stats.libraryId]; ok && old.requestedAt.After(requestedAt) {
		return
	}
	c.entries[stats.libraryId] = libStatsEntry{stats: stats, requestedAt: requestedAt}
}

// prune drops libraries that are no longer in libs.
func (c *libStatsCache) prune(libs []TdarrLibraryInfo) {
	current := make(map[string]bool, len(libs))
	for _, lib := range libs {
		current[lib.LibraryId] = true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for id := range c.entries {
		if !current[id] {
			delete(c.entries, id)
		}
	}
}

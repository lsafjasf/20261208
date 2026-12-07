package analytics

import (
	"sync"

	"learninganalytics/internal/models"
)

// cacheKey identifies a cached aggregation. The permission version is part of
// the key so entries produced under older permissions can never be served.
type cacheKey struct {
	userID      string
	granularity models.Granularity
	groupID     string
	period      string
	permVersion int64
}

// Cache holds computed aggregations. It is invalidated eagerly whenever
// permissions change, which guarantees old permission snapshots never leak.
type Cache struct {
	mu      sync.RWMutex
	entries map[cacheKey]models.IntervalResult
}

// NewCache creates an empty cache.
func NewCache() *Cache {
	return &Cache{entries: make(map[cacheKey]models.IntervalResult)}
}

// Get returns a cached result computed under the given permission version.
func (c *Cache) Get(key cacheKey) (models.IntervalResult, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	result, ok := c.entries[key]
	return result, ok
}

// Put stores a result under its permission-versioned key.
func (c *Cache) Put(key cacheKey, result models.IntervalResult) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[key] = result
}

// InvalidateUser drops every entry belonging to one user. Called immediately
// when that user's permissions change.
func (c *Cache) InvalidateUser(userID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key := range c.entries {
		if key.userID == userID {
			delete(c.entries, key)
		}
	}
}

// InvalidateAll drops the whole cache.
func (c *Cache) InvalidateAll() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.entries)
}

// Len reports the number of cached entries (used in tests).
func (c *Cache) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.entries)
}

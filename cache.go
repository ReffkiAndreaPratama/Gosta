package gosta

import (
	"strconv"
	"sync"
	"time"
)

// Cache is an in-memory cache with TTL. (file driver omitted; use Put/Forever.)
type Cache struct {
	mu    sync.RWMutex
	inner map[string]cacheEntry
}

type cacheEntry struct {
	value     string
	expiresAt int64 // unix seconds; 0 = forever
}

// NewCache returns a cache.
func NewCache() *Cache { return &Cache{inner: map[string]cacheEntry{}} }

func nowUnix() int64 { return time.Now().Unix() }

// Put stores a value with TTL seconds (0 = forever).
func (c *Cache) Put(key, value string, ttlSeconds int) {
	var exp int64
	if ttlSeconds > 0 {
		exp = nowUnix() + int64(ttlSeconds)
	}
	c.mu.Lock()
	c.inner[key] = cacheEntry{value: value, expiresAt: exp}
	c.mu.Unlock()
}

// Forever stores a value forever.
func (c *Cache) Forever(key, value string) { c.Put(key, value, 0) }

// Get returns a value.
func (c *Cache) Get(key string) (string, bool) {
	c.mu.RLock()
	e, ok := c.inner[key]
	c.mu.RUnlock()
	if !ok {
		return "", false
	}
	if e.expiresAt != 0 && nowUnix() >= e.expiresAt {
		c.Forget(key)
		return "", false
	}
	return e.value, true
}

// GetOr returns value or default.
func (c *Cache) GetOr(key, def string) string {
	if v, ok := c.Get(key); ok {
		return v
	}
	return def
}

// Has reports presence (non-expired).
func (c *Cache) Has(key string) bool { _, ok := c.Get(key); return ok }

// Forget removes a key.
func (c *Cache) Forget(key string) { c.mu.Lock(); delete(c.inner, key); c.mu.Unlock() }

// Flush clears all.
func (c *Cache) Flush() { c.mu.Lock(); c.inner = map[string]cacheEntry{}; c.mu.Unlock() }

// Remember returns cached or computes + caches.
func (c *Cache) Remember(key string, ttlSeconds int, fn func() string) string {
	if v, ok := c.Get(key); ok {
		return v
	}
	v := fn()
	c.Put(key, v, ttlSeconds)
	return v
}

// Increment atomically increments a numeric value.
func (c *Cache) Increment(key string, amount int) int64 {
	c.mu.Lock()
	e := c.inner[key]
	var cur int64
	if e.value != "" {
		cur, _ = strconv.ParseInt(e.value, 10, 64)
	}
	cur += int64(amount)
	c.inner[key] = cacheEntry{value: strconv.FormatInt(cur, 10), expiresAt: e.expiresAt}
	c.mu.Unlock()
	return cur
}

// Decrement atomically decrements.
func (c *Cache) Decrement(key string, amount int) int64 {
	c.mu.Lock()
	e := c.inner[key]
	var cur int64
	if e.value != "" {
		cur, _ = strconv.ParseInt(e.value, 10, 64)
	}
	cur -= int64(amount)
	if cur < 0 {
		cur = 0
	}
	c.inner[key] = cacheEntry{value: strconv.FormatInt(cur, 10), expiresAt: e.expiresAt}
	c.mu.Unlock()
	return cur
}

// TTLSeconds returns remaining TTL seconds; -1 if no expiry; -2 if missing.
func (c *Cache) TTLSeconds(key string) int {
	c.mu.RLock()
	e, ok := c.inner[key]
	c.mu.RUnlock()
	if !ok {
		return -2
	}
	if e.expiresAt == 0 {
		return -1
	}
	rem := e.expiresAt - nowUnix()
	if rem < 0 {
		return -2
	}
	return int(rem)
}

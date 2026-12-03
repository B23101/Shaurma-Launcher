// Package ttlcache — потокобезпечна мапа, записи якої застарівають через заданий час.
package ttlcache

import (
	"sync"
	"time"
)

type entry[V any] struct {
	value V
	at    time.Time
}

// Cache зберігає значення, які застарівають через TTL. Якщо max > 0, кеш очищується, коли записів стає більше за max.
type Cache[K comparable, V any] struct {
	ttl   time.Duration
	max   int
	mu    sync.Mutex
	items map[K]entry[V]
}

// New створює кеш із заданим часом життя й лімітом розміру (0 — без ліміту).
func New[K comparable, V any](ttl time.Duration, max int) *Cache[K, V] {
	return &Cache[K, V]{ttl: ttl, max: max, items: map[K]entry[V]{}}
}

// Get повертає значення, якщо воно є й не застаріло.
func (c *Cache[K, V]) Get(key K) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.items[key]
	if !ok || time.Since(e.at) > c.ttl {
		var zero V
		return zero, false
	}
	return e.value, true
}

// Set зберігає значення з поточним часом.
func (c *Cache[K, V]) Set(key K, value V) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.max > 0 && len(c.items) >= c.max {
		c.items = map[K]entry[V]{}
	}
	c.items[key] = entry[V]{value: value, at: time.Now()}
}

// Clear видаляє всі записи.
func (c *Cache[K, V]) Clear() {
	c.mu.Lock()
	c.items = map[K]entry[V]{}
	c.mu.Unlock()
}

// Edit викликає fn для кожного запису: fn може змінити значення, а false видаляє запис.
// Змінені записи зберігають свій час.
func (c *Cache[K, V]) Edit(fn func(key K, value *V) bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, e := range c.items {
		if !fn(k, &e.value) {
			delete(c.items, k)
			continue
		}
		c.items[k] = e
	}
}

// Prune видаляє застарілі записи.
func (c *Cache[K, V]) Prune() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, e := range c.items {
		if time.Since(e.at) > c.ttl {
			delete(c.items, k)
		}
	}
}

// Delete видаляє один запис.
func (c *Cache[K, V]) Delete(key K) {
	c.mu.Lock()
	delete(c.items, key)
	c.mu.Unlock()
}

package cache

import (
	"sync"
	"time"
)

type Clock interface {
	Now() time.Time
}

type systemClock struct{}

func (systemClock) Now() time.Time {
	return time.Now()
}

func System() Clock {
	return systemClock{}
}

type entry struct {
	value string
	at    time.Time
}

type Cache struct {
	mu    sync.Mutex
	clock Clock
	ttl   time.Duration
	items map[string]entry
}

func New(clock Clock, ttl time.Duration) *Cache {
	return &Cache{clock: clock, ttl: ttl, items: map[string]entry{}}
}

func (c *Cache) Set(key, value string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items[key] = entry{value: value, at: c.clock.Now()}
}

func (c *Cache) Get(key string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.items[key]
	if !ok || c.expired(e) {
		return "", false
	}
	return e.value, true
}

func (c *Cache) expired(e entry) bool {
	return c.clock.Now().Sub(e.at) >= c.ttl
}

func (c *Cache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, e := range c.items {
		if !c.expired(e) {
			n++
		}
	}
	return n
}

func (c *Cache) Purge() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for k, e := range c.items {
		if c.expired(e) {
			delete(c.items, k)
			n++
		}
	}
	return n
}

func (c *Cache) Close() error {
	return nil
}

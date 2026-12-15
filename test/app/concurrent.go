package app

import (
	"sync"
	"time"
)

type running struct {
	from, to time.Time
}

type concurrent struct {
	mu      sync.Mutex
	spans   []*running
	pending []func()
}

func (c *concurrent) begin() (*running, func()) {
	r := &running{from: time.Now()}
	c.mu.Lock()
	c.spans = append(c.spans, r)
	c.mu.Unlock()
	return r, func() {
		c.mu.Lock()
		r.to = time.Now()
		c.mu.Unlock()
	}
}

func (c *concurrent) began() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.spans[0].from
}

func (c *concurrent) overlapped(self *running) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, r := range c.spans {
		if r != self && (self.to.IsZero() || r.from.Before(self.to)) && (r.to.IsZero() || r.to.After(self.from)) {
			return true
		}
	}
	return false
}

func (c *concurrent) later(f func()) {
	c.mu.Lock()
	c.pending = append(c.pending, f)
	c.mu.Unlock()
}

func (c *concurrent) flush() {
	c.mu.Lock()
	pending := c.pending
	c.pending = nil
	c.mu.Unlock()
	for _, f := range pending {
		f()
	}
}

package native_test

import "sync"

// coverage tells a parent test whether every subtest of a key ran in this process, so an aggregate over them is judged only where it can hold.
type coverage struct {
	mu      sync.Mutex
	listed  bool
	planned map[string]int
	started map[string]int
}

func (c *coverage) list() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.listed = true
}

func (c *coverage) plan(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.planned == nil {
		c.planned = map[string]int{}
	}
	c.planned[key]++
}

func (c *coverage) start(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.started == nil {
		c.started = map[string]int{}
	}
	c.started[key]++
}

func (c *coverage) whole(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.listed && c.planned[key] == c.started[key]
}

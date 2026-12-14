package cache

import (
	"sync"
	"testing"
	"time"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (f *fakeClock) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

func (f *fakeClock) Advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = f.now.Add(d)
}

func (f *fakeClock) Sleep(d time.Duration) {
	f.Advance(d)
}

func newCache(t *testing.T) (*Cache, *fakeClock) {
	t.Helper()
	clk := &fakeClock{now: time.Unix(1000, 0)}
	return New(clk, time.Minute), clk
}

func settle() {
	time.Sleep(time.Millisecond)
}

func checkLen(t *testing.T, c *Cache, want int) {
	if got := c.Len(); got != want {
		t.Errorf("Len() = %d, want %d", got, want)
	}
}

func logState(t *testing.T, c *Cache) {
	t.Logf("len=%d", c.Len())
}

type is struct{ t *testing.T }

func newIs(t *testing.T) *is {
	t.Helper()
	return &is{t: t}
}

func (a *is) Equal(got, want string) {
	a.t.Helper()
	if got != want {
		a.t.Errorf("got %q, want %q", got, want)
	}
}

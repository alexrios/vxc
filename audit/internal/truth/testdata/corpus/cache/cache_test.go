package cache

import (
	"sync"
	"testing"
	"time"
)

func TestSetGet(t *testing.T) {
	c, _ := newCache(t)
	c.Set("a", "1")
	got, ok := c.Get("a")
	if !ok || got != "1" {
		t.Errorf("Get(a) = %q, %v", got, ok)
	}
	if _, ok := c.Get("missing"); ok {
		t.Error("Get(missing) found a value")
	}
}

func TestExpiry(t *testing.T) {
	c, clk := newCache(t)
	c.Set("a", "1")
	clk.Advance(2 * time.Minute)
	if _, ok := c.Get("a"); ok {
		t.Error("expired entry was returned")
	}
}

func TestLen(t *testing.T) {
	c, clk := newCache(t)
	c.Set("a", "1")
	c.Set("b", "2")
	checkLen(t, c, 2)
	clk.Advance(time.Hour)
	checkLen(t, c, 0)
}

func TestPurgeRemoves(t *testing.T) {
	c, clk := newCache(t)
	c.Set("a", "1")
	clk.Advance(time.Hour)
	c.Purge()
	checkLen(t, c, 0)
}

func TestCloseNil(t *testing.T) {
	c, _ := newCache(t)
	if err := c.Close(); err != nil {
		t.Errorf("Close() = %v", err)
	}
}

func TestFakeClockSleep(t *testing.T) {
	c, clk := newCache(t)
	c.Set("a", "1")
	clk.Sleep(time.Hour)
	if _, ok := c.Get("a"); ok {
		t.Error("entry survived the fake sleep")
	}
}

func TestConcurrentSet(t *testing.T) {
	c, _ := newCache(t)
	var wg sync.WaitGroup
	for i := range 4 {
		wg.Go(func() {
			c.Set(string(rune('a'+i)), "x")
		})
	}
	wg.Wait()
	settle()
	if got := c.Len(); got != 4 {
		t.Fatalf("Len() = %d, want 4", got)
	}
}

func TestFixtureOnly(t *testing.T) {
	c, _ := newCache(t)
	c.Set("a", "1")
	logState(t, c)
}

func TestIsSame(t *testing.T) {
	c, _ := newCache(t)
	c.Set("a", "1")
	got, _ := c.Get("a")
	is := newIs(t)
	is.Equal(got, got)
}

func TestIsEqual(t *testing.T) {
	c, _ := newCache(t)
	c.Set("a", "1")
	got, _ := c.Get("a")
	is := newIs(t)
	is.Equal(got, "1")
}

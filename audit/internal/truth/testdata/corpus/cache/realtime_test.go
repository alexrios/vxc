package cache

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestExpiryRealSleep(t *testing.T) {
	c := New(System(), 5*time.Millisecond)
	c.Set("a", "1")
	time.Sleep(20 * time.Millisecond)
	if _, ok := c.Get("a"); ok {
		t.Error("entry outlived its ttl")
	}
}

func TestWaitUntilFlag(t *testing.T) {
	var flag atomic.Bool
	go func() {
		time.Sleep(5 * time.Millisecond)
		flag.Store(true)
	}()
	if !WaitUntil(time.Second, flag.Load) {
		t.Error("flag never became true")
	}
}

func TestWaitUntilTimeout(t *testing.T) {
	if WaitUntil(3*time.Millisecond, func() bool { return false }) {
		t.Error("WaitUntil reported a condition that never held")
	}
}

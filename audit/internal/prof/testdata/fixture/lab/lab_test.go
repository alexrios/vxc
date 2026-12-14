package lab

import (
	"sync"
	"testing"
)

const heavy = 400000000

func TestGoroutine(t *testing.T) {
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		Burn(heavy)
	}()
	wg.Wait()
}

func TestParallelSub(t *testing.T) {
	for _, name := range []string{"a", "b"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			Burn(heavy / 2)
		})
	}
}

func TestFails(t *testing.T) {
	Burn(1000)
	t.Fatal("expected failure")
}

func TestIdle(t *testing.T) {
}

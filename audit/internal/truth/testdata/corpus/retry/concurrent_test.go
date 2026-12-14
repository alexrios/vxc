package retry

import (
	"sync"
	"testing"
	"time"
)

func TestDoConcurrentFatal(t *testing.T) {
	var wg sync.WaitGroup
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := Do(2, time.Millisecond, noSleep, okFn); err != nil {
				t.Fatalf("Do: %v", err)
			}
		}()
	}
	wg.Wait()
}

func TestDoConcurrentWgGo(t *testing.T) {
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			if err := Do(2, time.Millisecond, noSleep, okFn); err != nil {
				t.Fatalf("Do: %v", err)
			}
		})
	}
	wg.Wait()
}

func TestDoConcurrentError(t *testing.T) {
	var wg sync.WaitGroup
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := Do(2, time.Millisecond, noSleep, okFn); err != nil {
				t.Errorf("Do: %v", err)
			}
		}()
	}
	wg.Wait()
}

func TestDoConcurrentChan(t *testing.T) {
	errs := make(chan error, 3)
	for range 3 {
		go func() { errs <- Do(2, time.Millisecond, noSleep, okFn) }()
	}
	for range 3 {
		if err := <-errs; err != nil {
			t.Fatalf("Do: %v", err)
		}
	}
}

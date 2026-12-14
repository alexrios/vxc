package blocky

import (
	"sync"
	"testing"
	"time"
)

func TestWaitsOnChannel(t *testing.T) {
	ch := make(chan struct{})
	go func() {
		time.Sleep(40 * time.Millisecond)
		ch <- struct{}{}
	}()
	<-ch
}

func TestContendsOnMutex(t *testing.T) {
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			Hold(&mu, 30*time.Millisecond)
		}()
	}
	wg.Wait()
}

func TestQuiet(t *testing.T) {
	sum := 0
	for i := range 1000 {
		sum += i
	}
	if sum != 499500 {
		t.Fatal(sum)
	}
}

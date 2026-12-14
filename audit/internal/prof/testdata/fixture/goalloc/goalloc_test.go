package goalloc

import (
	"sync"
	"testing"
)

var sink []byte

func TestGoroutineAllocates(t *testing.T) {
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		sink = make([]byte, 1<<20)
		wg.Done()
	}()
	wg.Wait()
}

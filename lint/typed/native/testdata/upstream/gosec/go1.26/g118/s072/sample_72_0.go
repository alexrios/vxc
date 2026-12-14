package main

import (
	"context"
	"time"
)

func multipleGoroutines(ctx context.Context) {
	go func() { //@ diag("G118: Goroutine uses context.Background/TODO while request-scoped context is available")
		bg1 := context.Background()
		time.Sleep(time.Millisecond)
		_ = bg1
	}()
	go func() { //@ diag("G118: Goroutine uses context.Background/TODO while request-scoped context is available")
		bg2 := context.TODO()
		time.Sleep(time.Millisecond)
		_ = bg2
	}()
}

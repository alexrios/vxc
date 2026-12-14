package main

import (
	"context"
	"time"
)

func workerWithBackground(ctx context.Context) {
	go func() { //@ diag("G118: Goroutine uses context.Background/TODO while request-scoped context is available")
		bg := context.Background()
		time.Sleep(time.Second)
		_ = bg
	}()
}

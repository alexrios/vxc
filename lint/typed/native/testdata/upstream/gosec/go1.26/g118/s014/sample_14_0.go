package main

import (
	"context"
	"time"
)

func worker(ctx context.Context) {
	_ = ctx
	go func() { //@ diag("G118: Goroutine uses context.Background/TODO while request-scoped context is available")
		newCtx := context.Background()
		_, _ = context.WithTimeout(newCtx, time.Second) //@ diag("G118: context cancellation function returned by WithCancel/WithTimeout/WithDeadline is not called")
	}()
}

package main

import (
	"context"
	"time"
)

func startWorker(ctx context.Context) {
	go func() { //@ diag("G118: Goroutine uses context.Background/TODO while request-scoped context is available")
		newCtx, cancel := context.WithTimeout(context.TODO(), time.Second)
		defer cancel()
		_ = newCtx
	}()
}

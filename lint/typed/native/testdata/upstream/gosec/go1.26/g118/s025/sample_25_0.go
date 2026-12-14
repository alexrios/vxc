package main

import (
	"context"
	"time"
)

func leakyLoop(ctx context.Context) {
	for i := 0; i < 10; i++ {
		child, _ := context.WithTimeout(ctx, time.Second) //@ diag("G118: context cancellation function returned by WithCancel/WithTimeout/WithDeadline is not called")
		_ = child
	}
}

package main

import (
	"context"
	"time"
)

func work(ctx context.Context) {
	child, _ := context.WithTimeout(ctx, time.Second) //@ diag("G118: context cancellation function returned by WithCancel/WithTimeout/WithDeadline is not called")
	_ = child
}

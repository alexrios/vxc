package main

import (
	"context"
	"time"
)

func multipleViolations(ctx context.Context) {
	_, cancel1 := context.WithTimeout(ctx, time.Second) //@ diag("G118: context cancellation function returned by WithCancel/WithTimeout/WithDeadline is not called")
	_, cancel2 := context.WithTimeout(ctx, time.Second) //@ diag("G118: context cancellation function returned by WithCancel/WithTimeout/WithDeadline is not called")
	_, cancel3 := context.WithTimeout(ctx, time.Second) //@ diag("G118: context cancellation function returned by WithCancel/WithTimeout/WithDeadline is not called")
	_, _, _ = cancel1, cancel2, cancel3
}

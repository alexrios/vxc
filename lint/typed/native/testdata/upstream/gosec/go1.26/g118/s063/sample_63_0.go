package main

import (
	"context"
	"time"
)

func deadlineNotCalled(ctx context.Context) {
	deadline := time.Now().Add(time.Hour)
	child, _ := context.WithDeadline(ctx, deadline) //@ diag("G118: context cancellation function returned by WithCancel/WithTimeout/WithDeadline is not called")
	_ = child
}

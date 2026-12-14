package main

import (
	"context"
	"time"
)

func complexInfinite(ctx context.Context, ch <-chan int) {
	_ = ctx
	for {
		select {
		case <-ch:
			time.Sleep(time.Millisecond)
		default:
			time.Sleep(time.Millisecond) //@ diag("G118: Long-running loop performs calls without a ctx.Done() cancellation guard")
		}
	}
}

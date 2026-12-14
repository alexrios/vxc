package main

import (
	"context"
	"time"
)

func run(ctx context.Context) {
	for {
		time.Sleep(time.Second) //@ diag("G118: Long-running loop performs calls without a ctx.Done() cancellation guard")
	}
}

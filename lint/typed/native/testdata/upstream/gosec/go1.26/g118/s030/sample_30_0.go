package main

import (
	"context"
	"time"
)

func spawnWorkers(ctx context.Context) {
	for {
		go func() { //@ diag("G118: Long-running loop performs calls without a ctx.Done() cancellation guard")
			time.Sleep(time.Millisecond)
		}()
		time.Sleep(time.Second)
	}
}

package main

import (
	"context"
	"io"
	"time"
)

func readLoop(ctx context.Context, r io.Reader) {
	buf := make([]byte, 1024)
	for {
		r.Read(buf) //@ diag("G104: Errors unhandled"), diag("G118: Long-running loop performs calls without a ctx.Done() cancellation guard")
		time.Sleep(time.Millisecond)
	}
}

package main

import (
	"context"
	"os"
	"time"
)

func deferredWrites(ctx context.Context) {
	for {
		defer func() { //@ diag("G118: Long-running loop performs calls without a ctx.Done() cancellation guard")
			os.WriteFile("log.txt", []byte("data"), 0644) //@ diag("G104: Errors unhandled"), diag("G306: Expect WriteFile permissions to be 0600 or less")
		}()
		time.Sleep(time.Second)
	}
}

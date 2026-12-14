package main

import (
	"context"
	"net/http"
)

func headLoop(ctx context.Context) {
	for {
		http.Head("https://example.com") //@ diag("G118: Long-running loop performs calls without a ctx.Done() cancellation guard"), diag("G104: Errors unhandled")
	}
}

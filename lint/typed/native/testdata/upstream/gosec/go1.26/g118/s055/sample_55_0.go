package main

import (
	"context"
	"net/http"
)

func postLoop(ctx context.Context) {
	for {
		http.Post("https://example.com", "text/plain", nil) //@ diag("G118: Long-running loop performs calls without a ctx.Done() cancellation guard"), diag("G104: Errors unhandled")
	}
}

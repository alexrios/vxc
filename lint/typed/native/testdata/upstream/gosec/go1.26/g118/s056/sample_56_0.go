package main

import (
	"context"
	"net/http"
	"net/url"
)

func postFormLoop(ctx context.Context) {
	for {
		http.PostForm("https://example.com", url.Values{}) //@ diag("G104: Errors unhandled"), diag("G118: Long-running loop performs calls without a ctx.Done() cancellation guard")
	}
}

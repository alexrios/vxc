package main

import (
	"context"
	"net/http"
)

type HTTPClient interface {
	Do(*http.Request) (*http.Response, error)
}

func pollWithInterface(ctx context.Context, client HTTPClient) {
	for {
		req, _ := http.NewRequest("GET", "https://example.com", nil) //@ diag("G118: Long-running loop performs calls without a ctx.Done() cancellation guard")
		client.Do(req)                                               //@ diag("G104: Errors unhandled")
	}
}

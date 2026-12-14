package main

import (
	"context"
	"net/http"
)

func roundTripLoop(ctx context.Context, rt http.RoundTripper) {
	for {
		req, _ := http.NewRequest("GET", "https://example.com", nil) //@ diag("G118: Long-running loop performs calls without a ctx.Done() cancellation guard")
		rt.RoundTrip(req)                                            //@ diag("G104: Errors unhandled")
	}
}

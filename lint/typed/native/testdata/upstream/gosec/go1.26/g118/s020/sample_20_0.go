package main

import (
	"context"
	"net/http"
	"time"
)

func pollAPI(ctx context.Context) {
	for {
		resp, _ := http.Get("https://api.example.com")
		if resp != nil {
			resp.Body.Close() //@ diag("G104: Errors unhandled")
		}
		time.Sleep(time.Second) //@ diag("G118: Long-running loop performs calls without a ctx.Done() cancellation guard")
	}
}

package main

import (
	"context"
	"net/http"
	"time"
)

func handler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	_ = ctx
	go func() { //@ diag("G118: Goroutine uses context.Background/TODO while request-scoped context is available")
		child, _ := context.WithTimeout(context.Background(), time.Second) //@ diag("G118: context cancellation function returned by WithCancel/WithTimeout/WithDeadline is not called")
		_ = child
	}()
}

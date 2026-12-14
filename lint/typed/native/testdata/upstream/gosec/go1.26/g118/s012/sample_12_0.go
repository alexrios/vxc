package main

import (
	"context"
	"net/http"
)

func handler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	_ = ctx
	go func() { //@ diag("G118: Goroutine uses context.Background/TODO while request-scoped context is available")
		bg := context.TODO()
		_ = bg
	}()
}

package main

import (
	"log/slog"
	"net/http"
)

func handler(r *http.Request) {
	msg := r.URL.Query().Get("msg")
	slog.Warn(msg) // tainted message - should be flagged //@ diag("G706: Log injection via taint analysis")
}

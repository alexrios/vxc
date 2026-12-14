package main

import (
	"log/slog"
	"net/http"
)

func handler(r *http.Request) {
	// Exact pattern from issue #1622 - must not trigger G706.
	slog.Error("request failed", "err", "some err", "uri", r.RequestURI)
}

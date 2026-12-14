package main

import (
	"net/http"
	"net/url"
	"os"
)

func escapeHandler(r *http.Request) {
	raw := r.URL.Query().Get("file")
	restored, _ := url.PathUnescape(url.PathEscape(raw))
	os.Open(restored) //@ diag("G104: Errors unhandled"), diag("G304: Potential file inclusion via variable"), diag("G703: Path traversal via taint analysis")
}

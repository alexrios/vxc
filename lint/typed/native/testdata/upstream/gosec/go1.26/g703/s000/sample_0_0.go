package main

import (
	"net/http"
	"os"
)

func handler(r *http.Request) {
	path := r.URL.Query().Get("file")
	os.Open(path) //@ diag("G104: Errors unhandled"), diag("G304: Potential file inclusion via variable"), diag("G703: Path traversal via taint analysis")
}

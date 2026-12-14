package main

import (
	"net/http"
)

func handler(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("file")
	http.ServeFile(w, r, path) //@ diag("G703: Path traversal via taint analysis")
}

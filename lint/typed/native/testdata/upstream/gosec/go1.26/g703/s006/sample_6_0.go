package main

import (
	"net/http"
	"os"
	"path"
)

func pathCleanHandler(r *http.Request) {
	raw := r.URL.Query().Get("file")
	cleaned := path.Clean(raw)
	os.Open(cleaned) //@ diag("G104: Errors unhandled"), diag("G304: Potential file inclusion via variable"), diag("G703: Path traversal via taint analysis")
}

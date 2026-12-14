package main

import (
	"net/http"
)

func safeHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Length", "100")
	w.Write([]byte("response body")) //@ diag("G104: Errors unhandled")
}

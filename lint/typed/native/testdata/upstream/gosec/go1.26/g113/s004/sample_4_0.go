package main

import (
	"net/http"
)

func safeHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Transfer-Encoding", "chunked")
	w.Write([]byte("response body")) //@ diag("G104: Errors unhandled")
}

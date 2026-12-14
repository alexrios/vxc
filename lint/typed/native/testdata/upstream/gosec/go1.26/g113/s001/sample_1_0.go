package main

import (
	"net/http"
)

func handler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Length", "100")
	w.Header().Set("Transfer-Encoding", "chunked") //@ diag("G113: Setting both Transfer-Encoding and Content-Length headers may enable request smuggling attacks")
	w.Write([]byte("response body"))               //@ diag("G104: Errors unhandled")
}

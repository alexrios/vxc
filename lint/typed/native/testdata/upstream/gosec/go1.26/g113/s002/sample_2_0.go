package main

import (
	"net/http"
)

func handler(w http.ResponseWriter, r *http.Request) {
	header := w.Header()
	header.Set("Transfer-Encoding", "chunked")
	header.Set("Content-Length", "50") //@ diag("G113: Setting both Transfer-Encoding and Content-Length headers may enable request smuggling attacks")
	w.Write([]byte("data"))            //@ diag("G104: Errors unhandled")
}

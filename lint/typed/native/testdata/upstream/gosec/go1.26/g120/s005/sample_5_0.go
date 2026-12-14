package main

import "net/http"

func handler(w http.ResponseWriter, r *http.Request) {
	_ = w
	processUpload(r)
}

func processUpload(r *http.Request) {
	_ = r.ParseMultipartForm(32 << 20) //@ diag("G120: Unbounded form parsing in HTTP handlers can cause memory exhaustion")
}

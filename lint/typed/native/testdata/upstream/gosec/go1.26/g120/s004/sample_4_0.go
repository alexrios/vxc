package main

import "net/http"

func handler(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	_ = r.ParseMultipartForm(32 << 20) //@ diag("G120: Unbounded form parsing in HTTP handlers can cause memory exhaustion")
}

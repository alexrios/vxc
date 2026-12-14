package main

import (
	"net/http"
	"os"
)

func handler(w http.ResponseWriter, r *http.Request) {
	name := r.FormValue("name")
	http.ServeFileFS(w, r, os.DirFS("."), name) //@ diag("G703: Path traversal via taint analysis")
}

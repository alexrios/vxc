package main

import (
	"net/http"
)

func handler(w http.ResponseWriter, r *http.Request) {
	target := r.URL.Query().Get("next")
	http.Redirect(w, r, target, http.StatusFound) //@ diag("G710: Open redirect via taint analysis")
}

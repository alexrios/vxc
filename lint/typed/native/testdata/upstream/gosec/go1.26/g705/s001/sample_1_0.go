package main

import (
	"net/http"
)

func writeHandler(w http.ResponseWriter, r *http.Request) {
	data := r.FormValue("data")
	w.Write([]byte(data)) //@ diag("G104: Errors unhandled"), diag("G705: XSS via taint analysis")
}

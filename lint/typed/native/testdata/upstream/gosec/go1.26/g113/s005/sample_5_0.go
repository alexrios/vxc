package main

import (
	"net/http"
)

func anotherSafeHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write([]byte("{}")) //@ diag("G104: Errors unhandled")
}

package main

import (
	"net/http"
	"os"
)

func writeHandler(r *http.Request) {
	filename := r.FormValue("name")
	os.WriteFile(filename, []byte("data"), 0644) //@ diag("G703: Path traversal via taint analysis"), diag("G104: Errors unhandled"), diag("G306: Expect WriteFile permissions to be 0600 or less")
}

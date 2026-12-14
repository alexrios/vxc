package main

import (
	"net/http"
	"os"
	"path"
)

func handler(r *http.Request) {
	userFile := r.FormValue("file")
	safe := path.Base(userFile)
	os.Open(safe) //@ diag("G104: Errors unhandled"), diag("G304: Potential file inclusion via variable")
}

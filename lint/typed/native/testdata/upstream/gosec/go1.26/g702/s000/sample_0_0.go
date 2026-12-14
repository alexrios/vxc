package main

import (
	"net/http"
	"os/exec"
)

func handler(r *http.Request) {
	filename := r.URL.Query().Get("file")
	cmd := exec.Command("cat", filename) //@ diag("G702: Command injection via taint analysis"), diag("G204: Subprocess launched with variable")
	cmd.Run()                            //@ diag("G104: Errors unhandled")
}

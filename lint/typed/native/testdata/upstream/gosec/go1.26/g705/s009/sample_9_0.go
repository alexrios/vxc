package main

import (
	"fmt"
	"net/http"
	"os/exec"
)

func handler(w http.ResponseWriter, r *http.Request) {
	param := r.URL.Query().Get("cmd")
	out, _ := exec.Command("sh", "-c", param).Output() //@ diag("G204: Subprocess launched with variable"), diag("G702: Command injection via taint analysis")
	fmt.Fprint(w, string(out))                         //@ diag("G705: XSS via taint analysis")
}

func main() {
	http.HandleFunc("/run", handler)
	_ = http.ListenAndServe(":8080", nil) //@ diag("G114: Use of net/http serve function that has no support for setting timeouts")
}

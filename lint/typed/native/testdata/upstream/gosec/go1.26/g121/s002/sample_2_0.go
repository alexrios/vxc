package main

import "net/http"

func handler(w http.ResponseWriter, r *http.Request) {
	_ = w
	var cop http.CrossOriginProtection
	pattern := r.URL.Query().Get("bypass")
	cop.AddInsecureBypassPattern(pattern) //@ diag("G121: AddInsecureBypassPattern argument derived from request data can allow bypass of cross-origin protections")
}

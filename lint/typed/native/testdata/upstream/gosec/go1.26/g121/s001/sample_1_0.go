package main

import "net/http"

func setup() {
	var cop http.CrossOriginProtection
	cop.AddInsecureBypassPattern("/*") //@ diag("G121: Overbroad AddInsecureBypassPattern disables cross-origin protections for too many paths")
}

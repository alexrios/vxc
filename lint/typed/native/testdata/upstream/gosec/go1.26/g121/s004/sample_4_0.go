package main

import "net/http"

func setup() {
	var cop http.CrossOriginProtection
	cop.AddInsecureBypassPattern("/status")
	cop.AddInsecureBypassPattern("/metrics")
}

package main

import (
	"net/http"
	"os"
)

func fetchFromEnv() {
	target := os.Getenv("TARGET_URL")
	http.Post(target, "text/plain", nil) //@ diag("G704: SSRF via taint analysis"), diag("G104: Errors unhandled"), diag("G107: Potential HTTP request made with variable url")
}

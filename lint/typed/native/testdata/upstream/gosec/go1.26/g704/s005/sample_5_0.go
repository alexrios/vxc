package main

import (
	"net/http"
)

func handler(r *http.Request) {
	target := r.URL.Query().Get("url")
	http.Get(target) //nolint:errcheck //@ diag("G704: SSRF via taint analysis"), diag("G104: Errors unhandled"), diag("G107: Potential HTTP request made with variable url")
}

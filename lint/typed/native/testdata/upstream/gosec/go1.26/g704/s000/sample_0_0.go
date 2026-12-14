package main

import (
	"net/http"
)

func handler(r *http.Request) {
	url := r.URL.Query().Get("url")
	http.Get(url) //@ diag("G704: SSRF via taint analysis"), diag("G104: Errors unhandled"), diag("G107: Potential HTTP request made with variable url")
}

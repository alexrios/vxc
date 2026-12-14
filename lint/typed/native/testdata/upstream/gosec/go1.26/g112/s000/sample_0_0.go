package main

import (
	"fmt"
	"net/http"
)

func main() {
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "Hello, %s!", r.URL.Path[1:]) //@ diag("G705: XSS via taint analysis")
	})
	err := (&http.Server{ //@ diag("G112: Potential Slowloris Attack because ReadHeaderTimeout is not configured in the http.Server")
		Addr: ":1234",
	}).ListenAndServe()
	if err != nil {
		panic(err)
	}
}

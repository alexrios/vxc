package main

import (
	"fmt"
	"log"
	"net/http"
	_ "net/http/pprof" //@ diag("G108: Profiling endpoint is automatically exposed on /debug/pprof")
)

func main() {
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "Hello World!")
	})
	log.Fatal(http.ListenAndServe(":8080", nil)) //@ diag("G114: Use of net/http serve function that has no support for setting timeouts")
}

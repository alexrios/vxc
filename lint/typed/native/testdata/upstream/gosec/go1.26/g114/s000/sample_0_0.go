package main

import (
	"log"
	"net/http"
)

func main() {
	err := http.ListenAndServe(":8080", nil) //@ diag("G114: Use of net/http serve function that has no support for setting timeouts")
	log.Fatal(err)
}

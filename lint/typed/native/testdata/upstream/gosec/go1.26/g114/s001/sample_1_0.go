package main

import (
	"log"
	"net/http"
)

func main() {
	err := http.ListenAndServeTLS(":8443", "cert.pem", "key.pem", nil) //@ diag("G114: Use of net/http serve function that has no support for setting timeouts")
	log.Fatal(err)
}

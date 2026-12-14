package main

import (
	"log"
	"net"
	"net/http"
)

func main() {
	l, err := net.Listen("tcp", ":8443") //@ diag("G102: Binds to all network interfaces")
	if err != nil {
		log.Fatal(err)
	}
	defer l.Close()
	err = http.ServeTLS(l, nil, "cert.pem", "key.pem") //@ diag("G114: Use of net/http serve function that has no support for setting timeouts")
	log.Fatal(err)
}

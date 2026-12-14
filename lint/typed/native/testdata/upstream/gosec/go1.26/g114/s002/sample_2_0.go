package main

import (
	"log"
	"net"
	"net/http"
)

func main() {
	l, err := net.Listen("tcp", ":8080") //@ diag("G102: Binds to all network interfaces")
	if err != nil {
		log.Fatal(err)
	}
	defer l.Close()
	err = http.Serve(l, nil) //@ diag("G114: Use of net/http serve function that has no support for setting timeouts")
	log.Fatal(err)
}

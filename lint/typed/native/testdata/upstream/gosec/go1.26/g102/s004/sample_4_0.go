package main

import (
	"log"
	"net"
)

const addr = "0.0.0.0:2000"

func main() {
	l, err := net.Listen("tcp", addr) //@ diag("G102: Binds to all network interfaces")
	if err != nil {
		log.Fatal(err)
	}
	defer l.Close()
}

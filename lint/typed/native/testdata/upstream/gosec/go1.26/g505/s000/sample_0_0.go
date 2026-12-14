package main

import (
	"crypto/sha1" //@ diag("G505: Blocklisted import crypto/sha1: weak cryptographic primitive")
	"fmt"
	"os"
)

func main() {
	for _, arg := range os.Args {
		fmt.Printf("%x - %s\n", sha1.Sum([]byte(arg)), arg) //@ diag("G401: Use of weak cryptographic primitive")
	}
}

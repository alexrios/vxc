package main

import (
	"crypto/sha1" //@ diag("G505: Blocklisted import crypto/sha1: weak cryptographic primitive")
	"fmt"
	"io"
	"log"
	"os"
)

func main() {
	f, err := os.Open("file.txt")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()

	h := sha1.New() //@ diag("G401: Use of weak cryptographic primitive")
	if _, err := io.Copy(h, f); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%x", h.Sum(nil))
}

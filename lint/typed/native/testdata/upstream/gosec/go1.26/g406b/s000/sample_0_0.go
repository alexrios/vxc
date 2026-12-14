package main

import (
	"encoding/hex"
	"fmt"

	"golang.org/x/crypto/ripemd160" //@ diag("G507: Blocklisted import golang.org/x/crypto/ripemd160: deprecated and weak cryptographic primitive")
)

func main() {
	h := ripemd160.New() //@ diag("G406: Use of deprecated weak cryptographic primitive")
	h.Write([]byte("test"))
	fmt.Println(hex.EncodeToString(h.Sum(nil)))
}

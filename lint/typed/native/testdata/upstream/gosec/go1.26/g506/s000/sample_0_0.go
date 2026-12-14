package main

import (
	"encoding/hex"
	"fmt"

	"golang.org/x/crypto/md4" //@ diag("G506: Blocklisted import golang.org/x/crypto/md4: deprecated and weak cryptographic primitive")
)

func main() {
	h := md4.New() //@ diag("G406: Use of deprecated weak cryptographic primitive")
	h.Write([]byte("test"))
	fmt.Println(hex.EncodeToString(h.Sum(nil)))
}

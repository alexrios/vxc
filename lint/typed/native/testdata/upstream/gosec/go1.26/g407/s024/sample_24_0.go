package main

import (
	"crypto/aes"
	"crypto/cipher"
)

var globalIV = []byte("1234567812345678")

func wrapper(iv []byte, b cipher.Block) {
	cipher.NewCTR(b, iv)
}

func main() {
	b, _ := aes.NewCipher([]byte("1234567812345678"))
	wrapper(globalIV, b) //@ diag("G407: Use of hardcoded IV/nonce for encryption by passing a parameter to a function and by passing pointer which points to hardcoded variable by passing hardcoded global")
}

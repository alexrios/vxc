package main

import (
	"crypto/cipher"
)

func myBadCipher(n int, block cipher.Block) cipher.Stream {
	iv := make([]byte, n)
	return cipher.NewCTR(block, iv) //@ diag("G407: Use of hardcoded IV/nonce for encryption by passing a zeroed buffer from make")
}

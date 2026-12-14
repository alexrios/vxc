package main

import (
	"crypto/cipher"
)

func pointerUnOpIV(block cipher.Block) {
	iv := make([]byte, 16) // Hardcoded
	ptr := &iv
	stream := cipher.NewCTR(block, *ptr) //@ diag("G407: Use of hardcoded IV/nonce for encryption by passing a zeroed buffer from make")
	_ = stream
}

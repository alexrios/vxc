package main

import (
	"crypto/cipher"
	"crypto/des" //@ diag("G502: Blocklisted import crypto/des: weak cryptographic primitive")
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
)

func main() {
	block, err := des.NewCipher([]byte("sekritz")) //@ diag("G405: Use of weak cryptographic primitive")
	if err != nil {
		panic(err)
	}
	plaintext := []byte("I CAN HAZ SEKRIT MSG PLZ")
	ciphertext := make([]byte, des.BlockSize+len(plaintext))
	iv := ciphertext[:des.BlockSize]
	if _, err := io.ReadFull(rand.Reader, iv); err != nil {
		panic(err)
	}
	stream := cipher.NewCFBEncrypter(block, iv) //@ diag("G407: Use of hardcoded IV/nonce for encryption by passing hardcoded slice/array by passing a zeroed buffer from make")
	stream.XORKeyStream(ciphertext[des.BlockSize:], plaintext)
	fmt.Println("Secret message is: %s", hex.EncodeToString(ciphertext))
}

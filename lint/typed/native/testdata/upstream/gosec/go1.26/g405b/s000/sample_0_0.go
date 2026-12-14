package main

import (
	"crypto/rc4" //@ diag("G503: Blocklisted import crypto/rc4: weak cryptographic primitive")
	"fmt"
)

func main() {
	// Weakness: Usage of weak encryption algorithm

	c, _ := rc4.NewCipher([]byte("mySecret")) //@ diag("G405: Use of weak cryptographic primitive")

	data := []byte("hello world")
	fmt.Println("Plain", string(data))
	c.XORKeyStream(data, data)

	cryptCipher2, _ := rc4.NewCipher([]byte("mySecret")) //@ diag("G405: Use of weak cryptographic primitive")

	fmt.Println("Encrypted", string(data))
	cryptCipher2.XORKeyStream(data, data)

	fmt.Println("Plain Decrypted", string(data))
}

package main

import "crypto/rand"

func main() {
	b := make([]byte, 8)
	rand.Read(b)
	_ = b
}

package main

import "crypto/rand"

func main() {
	good, _ := rand.Read(nil)
	println(good)
}

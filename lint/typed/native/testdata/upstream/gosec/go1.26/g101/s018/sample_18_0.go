package main

import "fmt"

const (
	apiKey = "KjasdlkjapoIKLlka98098sdf012U" //@ diag("G101: Potential hardcoded credentials")
)

func main() {
	fmt.Println(apiKey)
}

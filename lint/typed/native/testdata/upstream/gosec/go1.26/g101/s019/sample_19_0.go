package main

import "fmt"

var (
	apiKey string
)

func main() {
	apiKey = "KjasdlkjapoIKLlka98098sdf012U" //@ diag("G101: Potential hardcoded credentials")
	fmt.Println(apiKey)
}

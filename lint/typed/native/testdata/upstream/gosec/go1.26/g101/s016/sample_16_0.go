package main

import "fmt"

const (
	cred = "KjasdlkjapoIKLlka98098sdf012U/rL2sLdBqOHQUlt5Z6kCgKGDyCFA==" //@ diag("G101: Potential hardcoded credentials")
)

func main() {
	fmt.Println(cred)
}

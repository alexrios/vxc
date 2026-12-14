package main

import "fmt"

var (
	cred string
)

func main() {
	cred = "KjasdlkjapoIKLlka98098sdf012U/rL2sLdBqOHQUlt5Z6kCgKGDyCFA==" //@ diag("G101: Potential hardcoded credentials")
	fmt.Println(cred)
}

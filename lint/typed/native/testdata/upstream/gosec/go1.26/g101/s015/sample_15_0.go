package main

import "fmt"

var (
	pw string
)

func main() {
	pw = "KjasdlkjapoIKLlka98098sdf012U/rL2sLdBqOHQUlt5Z6kCgKGDyCFA==" //@ diag("G101: Potential hardcoded credentials")
	fmt.Println(pw)
}

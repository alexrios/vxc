package main

import "fmt"

const (
	bearer = "Bearer: 2lkjdfoiuwer092834kjdwf09" //@ diag("G101: Potential hardcoded credentials")
)

func main() {
	fmt.Println(bearer)
}

package main

import "fmt"

var (
	bearer string
)

func main() {
	bearer = "Bearer: 2lkjdfoiuwer092834kjdwf09" //@ diag("G101: Potential hardcoded credentials")
	fmt.Println(bearer)
}

package main

import "fmt"

func main() {
	var password string
	if password != "f62e5bcda4fae4f82370da0c6f20697b8f8447ef" { //@ diag("G101: Potential hardcoded credentials")
		fmt.Println("password equality")
	}
}

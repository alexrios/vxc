package main

import "fmt"

const password = "f62e5bcda4fae4f82370da0c6f20697b8f8447ef" //@ diag("G101: Potential hardcoded credentials")

func main() {
	username := "admin"
	fmt.Println("Doing something with: ", username, password)
}

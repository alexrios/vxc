package main

import "fmt"

func main() {
	url := "https://username:abcdef0123456789abcdef0123456789abcdef01@contoso.com/" //@ diag("G101: Potential hardcoded credentials: Password in URL")
	fmt.Println(url)
}

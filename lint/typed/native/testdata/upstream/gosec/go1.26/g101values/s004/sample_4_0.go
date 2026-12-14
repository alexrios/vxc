package main

import "fmt"

func main() {
	awsAccessKeyID := "AKIAI44QH8DHBEXAMPLE" //@ diag("G101: Potential hardcoded credentials: AWS API Key")
	fmt.Println(awsAccessKeyID)
}

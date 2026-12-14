package main

import "fmt"

func main() {
	awsTemporaryAccessKeyID := "ASIAI44QH8DHBEXAMPLE" //@ diag("G101: Potential hardcoded credentials: AWS Temporary Access Key")
	fmt.Println(awsTemporaryAccessKeyID)
}

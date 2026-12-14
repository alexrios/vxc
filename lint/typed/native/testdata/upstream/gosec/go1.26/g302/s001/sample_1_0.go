package main

import (
	"fmt"
	"os"
)

func main() {
	_, err := os.OpenFile("/tmp/thing", os.O_CREATE|os.O_WRONLY, 0666) //@ diag("G302: Expect file permissions to be 0600 or less")
	if err != nil {
		fmt.Println("Error opening a file!")
		return
	}
}

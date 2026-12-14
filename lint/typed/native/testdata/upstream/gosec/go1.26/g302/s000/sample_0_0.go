package main

import (
	"fmt"
	"os"
)

func main() {
	err := os.Chmod("/tmp/somefile", 0777) //@ diag("G302: Expect file permissions to be 0600 or less")
	if err != nil {
		fmt.Println("Error when changing file permissions!")
		return
	}
}

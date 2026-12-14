package main

import (
	"fmt"
	"os"
)

func main() {
	err := os.MkdirAll("/tmp/mydir", 0777) //@ diag("G301: Expect directory permissions to be 0750 or less")
	if err != nil {
		fmt.Println("Error when creating a directory!")
		return
	}
}

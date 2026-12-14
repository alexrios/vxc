package main

import (
	"io/ioutil"
	"log"
	"os"
)

func main() {
	f2 := os.Getenv("tainted_file2")
	body, err := ioutil.ReadFile("/tmp/" + f2) //@ diag("G304: Potential file inclusion via variable"), diag("G703: Path traversal via taint analysis")
	if err != nil {
		log.Printf("Error: %v\n", err)
	}
	log.Print(body) //@ diag("G706: Log injection via taint analysis")
}

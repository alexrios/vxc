package main

import (
	"io/ioutil"
	"log"
	"os"
)

func main() {
	f := os.Getenv("tainted_file")
	body, err := ioutil.ReadFile(f) //@ diag("G304: Potential file inclusion via variable"), diag("G703: Path traversal via taint analysis")
	if err != nil {
		log.Printf("Error: %v\n", err)
	}
	log.Print(body) //@ diag("G706: Log injection via taint analysis")

}

package main

import (
	"io/ioutil"
	"log"
	"os"
	"path/filepath"
)

func main() {
	dir := os.Getenv("server_root")
	f3 := os.Getenv("tainted_file3")
	// edge case where both a binary expression and file Join are used.
	body, err := ioutil.ReadFile(filepath.Join("/var/"+dir, f3)) //@ diag("G304: Potential file inclusion via variable"), diag("G703: Path traversal via taint analysis")
	if err != nil {
		log.Printf("Error: %v\n", err)
	}
	log.Print(body) //@ diag("G706: Log injection via taint analysis")
}

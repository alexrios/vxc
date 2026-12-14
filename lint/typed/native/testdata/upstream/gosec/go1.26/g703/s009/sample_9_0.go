package main

import (
	"os"
	"path/filepath"
)

func main() {
	filename := os.Getenv("FILE")
	filename, _ = filepath.Abs(filename)
	os.ReadFile(filename) //@ diag("G703: Path traversal via taint analysis"), diag("G104: Errors unhandled"), diag("G304: Potential file inclusion via variable")
}

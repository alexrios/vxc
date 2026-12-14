package main

import (
	"os"
)

func openFromArgs() {
	if len(os.Args) > 1 {
		os.Open(os.Args[1]) //@ diag("G703: Path traversal via taint analysis"), diag("G104: Errors unhandled")
	}
}

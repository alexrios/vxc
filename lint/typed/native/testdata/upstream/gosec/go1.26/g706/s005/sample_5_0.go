package main

import (
	"log"
	"os"
)

func logArgs() {
	input := os.Args[1]
	log.Println("Processing:", input) //@ diag("G706: Log injection via taint analysis")
}

package main

import (
	"os"
	"os/exec"
)

func dynamicCommand() {
	userInput := os.Args[1]
	exec.Command("sh", "-c", userInput).Run() //@ diag("G702: Command injection via taint analysis"), diag("G104: Errors unhandled"), diag("G204: Subprocess launched with variable")
}

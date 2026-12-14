package main

import (
	"fmt"
	"syscall"
)

func RunCmd(command string) {
	_, _, err := syscall.StartProcess(command, []string{}, nil) //@ diag("G204: Subprocess launched with a potential tainted input or cmd arguments")
	if err != nil {
		fmt.Printf("Error: %v\n", err)
	}
}

func main() {
	RunCmd("sleep")
}

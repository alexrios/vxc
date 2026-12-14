package main

import (
	"os/exec"
)

// Indirect use: assign parameter to local variable before use.
// Included for comparison/regression testing.
func vulnerable(command string) {
	cmdStr := command                      // local assignment
	_ = exec.Command("bash", "-c", cmdStr) //@ diag("G204: Subprocess launched with variable")
}

func main() {
	vulnerable("echo safe")
}

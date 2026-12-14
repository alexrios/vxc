package main

import (
	"os"
)

func safeOpen() {
	// Safe - no user input
	os.Open("/var/log/app.log") //@ diag("G104: Errors unhandled")
}

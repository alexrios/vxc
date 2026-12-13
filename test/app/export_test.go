package app

import "time"

func noNote(error) string { return "" }

// ShortenKill sets the grace before a test binary past its timeout is quit and before it is killed, and returns the restore.
func ShortenKill(quit, kill time.Duration) func() {
	q, k := quitGrace, killGrace
	quitGrace, killGrace = quit, kill
	return func() { quitGrace, killGrace = q, k }
}

var ToolchainVetSet = toolchainVetSet

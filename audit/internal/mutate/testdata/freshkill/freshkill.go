package freshkill

import "time"

var (
	primed bool
	seen   bool
)

func Prime() { primed = true }

func Mark() bool {
	if primed {
		return false
	}
	first := !seen
	seen = true
	return first
}

func Stamp() int64 { return time.Now().UnixNano() }

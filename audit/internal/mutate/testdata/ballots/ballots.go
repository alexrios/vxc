package ballots

import "time"

var now = time.Now

func Add(a, b int) int {
	return a + b
}

func Tick(a, b int) int {
	_ = now()
	return a + b
}

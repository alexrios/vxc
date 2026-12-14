package nondetkill2

func Double(n int) int {
	if n < 0 {
		return 0
	}
	return n * 2
}

var touched int

func Touch() {
	touched++
}

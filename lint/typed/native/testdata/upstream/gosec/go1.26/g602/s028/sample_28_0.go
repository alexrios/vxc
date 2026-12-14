package main

func main() {
	var s [20]int
	for i := 18; i <= 22; i++ {
		s[i] = i //@ diag("G602: slice index out of range")
	}
}

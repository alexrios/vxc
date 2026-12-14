package main

func main() {
	s := make([]int, 16)
	for i := 10; i < 17; i++ {
		s[i] = i //@ diag("G602: slice index out of range")
	}
}

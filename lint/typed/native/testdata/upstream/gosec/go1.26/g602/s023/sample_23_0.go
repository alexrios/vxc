package main

func main() {
	var s []int
	for i := 10; i < 17; i++ {
		s[i] = i //@ diag("G602: slice index out of range")
	}
}

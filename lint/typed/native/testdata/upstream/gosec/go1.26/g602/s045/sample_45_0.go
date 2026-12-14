package main

func main() {
	var a [10]int
	k := 11
	_ = a[:5:k] //@ diag("G602: slice bounds out of range")
}

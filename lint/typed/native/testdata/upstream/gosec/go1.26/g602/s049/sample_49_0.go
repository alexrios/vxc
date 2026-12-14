package main

func main() {
	var buf [2]byte
	copy(buf[:], []byte("ab"))
	idx := 3
	_ = buf[idx] //@ diag("G602: slice index out of range")
}

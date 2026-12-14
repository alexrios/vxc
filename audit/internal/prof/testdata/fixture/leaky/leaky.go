package leaky

var retained [][]byte

func Retain(n int) {
	retained = append(retained, make([]byte, n))
}

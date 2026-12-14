package lab

var Sink int

func Burn(n int) int {
	sum := 0
	for i := range n {
		sum += i ^ (sum >> 3)
	}
	Sink = sum
	return sum
}

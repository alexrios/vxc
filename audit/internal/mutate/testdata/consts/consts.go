package consts

const (
	Size  = 4 * 8
	Spare = 10 - 3
	Zero  = 5 * 0
	Label = "a" + "b"
)

func Bytes(n int) int { return n + Size }

func Name() string { return Label }

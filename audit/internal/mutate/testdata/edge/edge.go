package edge

func Classify(x, max int) int {
	if x == max {
		return 2
	}
	if x > max {
		return 1
	}
	return 0
}

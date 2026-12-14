package foreign

func Triple(n int) int {
	total := 0
	for range 3 {
		total += n
	}
	return total
}

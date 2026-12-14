package mapflip

func Add(a, b int) int {
	return a + b
}

func Total(m map[string]int) int {
	t := 0
	for _, v := range m {
		t += v
	}
	return t
}

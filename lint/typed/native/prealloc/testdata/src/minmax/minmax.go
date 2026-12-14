package minmax

func conjunctiveWithMin(m, n int) {
	var x []int // want "Consider preallocating x with capacity min\\(n, 5, m\\)$" "Consider preallocating x with capacity min\\(n, 5, m\\)$"
	for i := 0; i < m && i < min(n, 5); i++ {
		x = append(x, i)
	}
}

func conjunctiveWithMinOnTheLeft(m, n int) {
	var x []int // want "Consider preallocating x with capacity min\\(n, 5, m\\)$" "Consider preallocating x with capacity min\\(n, 5, m\\)$"
	for i := 0; i < min(n, 5) && i < m; i++ {
		x = append(x, i)
	}
}

func disjunctiveWithMax(m, n int) {
	var x []int // want "Consider preallocating x with capacity max\\(n, 5, m\\)$" "Consider preallocating x with capacity max\\(n, 5, m\\)$"
	for i := 0; i < m || i < max(n, 5); i++ {
		x = append(x, i)
	}
}

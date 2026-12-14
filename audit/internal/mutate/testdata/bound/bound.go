package bound

type Flag bool

func Adult(age int) bool { return age >= 18 }

func Total(a, b int) int { return a + b }

func Scale(x int) int {
	y := x * 3
	return y
}

func Rate(n, d int) int {
	var r int
	r = n / d
	return r
}

func InRange(x, lo, hi int) bool { return x >= lo && x <= hi }

func Pick(s []int, i int) bool { return i < len(s) && s[i] > 0 }

func Below(a, b int) Flag { return a < b }

func Label(s string) string { return s + "!" }

func Count(xs []int) int {
	n := 0
	for range xs {
		n++
	}
	return n
}

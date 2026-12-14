package suitestate

var seeded bool

func Seed() {
	seeded = true
}

func Scaled(a int) int {
	if seeded {
		return a * 3
	}
	return a
}

package fixture

import (
	"regexp"
	"strconv"
)

func SlowRegexp(n int) int {
	hits := 0
	for i := range n {
		re := regexp.MustCompile(`^item-(\d+)-[a-z]+$`)
		if re.MatchString("item-" + strconv.Itoa(i) + "-abc") {
			hits++
		}
	}
	return hits
}

func Fast(n int) int {
	sum := 0
	for i := range n {
		sum += i * i % 7
	}
	return sum
}

func Helper(n int) int {
	return Fast(n) + 1
}

func Twice(n int) int { return n * 2 }

func Spin(n int) int {
	sum := 0
	for i := range n {
		sum += i
	}
	return sum
}

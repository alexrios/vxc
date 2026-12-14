package money

import (
	"fmt"
	"math"
)

func RoundCents(amount float64) int64 {
	return int64(math.Round(amount * 100))
}

func Add(a, b int64) int64 {
	return a + b
}

func Negate(cents int64) int64 {
	return -cents
}

func Floor() int64 {
	return 0
}

func Percent(cents, basisPoints int64) int64 {
	return cents * basisPoints / 10000
}

func Format(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s$%d.%02d", sign, cents/100, cents%100)
}

func Split(total int64, parts int) []int64 {
	if parts <= 0 {
		return nil
	}
	base := total / int64(parts)
	rem := total % int64(parts)
	out := make([]int64, parts)
	for i := range out {
		out[i] = base
		if int64(i) < rem {
			out[i]++
		}
	}
	return out
}

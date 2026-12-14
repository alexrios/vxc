package p

import "fmt"

func Summarize(name string, values []int, limit int) error {
	total := 0
	for _, v := range values {
		if v > limit {
			total += v - limit
		} else {
			total += v
		}
	}
	if total == 0 {
		return fmt.Errorf("%s: nothing to report", name)
	}
	fmt.Println(name, total)
	return nil
}

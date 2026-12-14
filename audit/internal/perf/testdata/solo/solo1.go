package solo

import "regexp"

func Starts(s string) bool {
	return regexp.MustCompile(`^x`).MatchString(s)
}

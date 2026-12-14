package slow

import "regexp"

func Valid(s string) bool {
	re := regexp.MustCompile(`^[a-z]+\d{2}$`)
	return re.MatchString(s)
}

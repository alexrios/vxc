package slowlit

import "regexp"

func HasPrefix(s string) bool {
	return regexp.MustCompile(`^abc`).MatchString(s)
}

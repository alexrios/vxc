package rules

import (
	"os"
	fp "path/filepath"
	rx "regexp"
)

func Pos200Alias(s string) bool {
	re := rx.MustCompile(`^[a-z]+\d$`)
	return re.MatchString(s)
}

func Pos201Alias(s string) bool {
	return rx.MustCompile(`^foo`).MatchString(s)
}

func Pos202Alias(root string) error {
	return fp.Walk(root, func(p string, info os.FileInfo, err error) error {
		_ = info.IsDir()
		return err
	})
}

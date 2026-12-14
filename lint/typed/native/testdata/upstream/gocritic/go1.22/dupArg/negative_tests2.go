package checker_test

import (
	"example.com/importable/strings"
)

func nonStdPackage() {
	strings.Contains("")

	var x string
	strings.Contains(x, x)
}

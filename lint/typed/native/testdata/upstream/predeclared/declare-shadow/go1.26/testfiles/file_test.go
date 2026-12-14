package rune

import "testing"

func TestF1(t *testing.T) {
	type println func() //@ diag(re`^println: shadows predeclared identifier$`), diag(re`^println: same name as predeclared identifier$`)
}

package cmpdiff

import (
	"testing"

	"fixture/cmp/internal/diff"
)

func TestUsesTheDiffLibrary(t *testing.T) {
	diff.Difference(1 << 10)
}

func TestPlain(t *testing.T) {
	s := make([]byte, 100)
	_ = s
}

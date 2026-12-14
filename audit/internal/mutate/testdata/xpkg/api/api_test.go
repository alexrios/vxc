package api

import (
	"strings"
	"testing"

	"example.com/xpkg/util"
)

func TestSum(t *testing.T) {
	if got := Sum([]int{1, 2}); got != 6 {
		t.Errorf("Sum = %d, want 6", got)
	}
}

func TestTagWeak(t *testing.T) {
	if strings.Contains(util.Tag(5), "\n") {
		t.Error("tag must be a single line")
	}
}

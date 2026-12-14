package ledger

import (
	"strings"
	"testing"

	"example.com/corpus/helper"
)

func TestTotal(t *testing.T) {
	if got := Total([]int{1, 2}); got != 9 {
		t.Errorf("Total = %d, want 9", got)
	}
}

func TestLabelWeak(t *testing.T) {
	if strings.Contains(helper.Label(5), "\n") {
		t.Error("label must be a single line")
	}
}

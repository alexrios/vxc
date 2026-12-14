package sleep

import (
	"testing"
	clock "time"
)

type napper struct{}

func (napper) Sleep() {}

func TestLocalTimeVar(t *testing.T) {
	time := napper{}
	time.Sleep()
	_ = clock.Second
	t.Error("x")
}

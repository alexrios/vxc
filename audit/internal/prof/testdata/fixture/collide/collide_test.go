package collide

import (
	"testing"
)

func TestSum(t *testing.T) {
	if Sum() == 0 {
		t.Fatal("zero")
	}
	go func() { sink = append(sink, 1) }()
}

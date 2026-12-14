package repeat

import "testing"

var ran bool

func TestOncePerProcess(t *testing.T) {
	if ran {
		t.Fatal("ran twice in one process")
	}
	ran = true
	if Double(2) != 4 {
		t.Fatal("wrong")
	}
}

func TestPos(t *testing.T) {
	if !Pos(5) || Pos(-5) {
		t.Fatal("wrong")
	}
}

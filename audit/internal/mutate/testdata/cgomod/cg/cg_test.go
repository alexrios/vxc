package cg

import "testing"

func TestAdd(t *testing.T) {
	if Add(2, 3) != 5 {
		t.Fatal("add")
	}
	c := &Counter{}
	if Bump(c, 2) != 4 || Bump(c, -1) != 4 {
		t.Fatal("bump")
	}
}

package primekill

import "testing"

func TestAAdvance(t *testing.T) {
	Advance()
}

func TestBReset(t *testing.T) {
	Reset()
	if Level() != 0 {
		t.Fatal("reset left the level up")
	}
}

package core

import "testing"

func TestDouble(t *testing.T) {
	if got := Double(2); got != 4 {
		t.Fatalf("Double(2) = %d, want 4", got)
	}
}

func TestTriple(t *testing.T) {
	if got := Triple(2); got != 6 {
		t.Fatalf("Triple(2) = %d, want 6", got)
	}
}

func TestQuad(t *testing.T) {
	if got := Quad(3); got != 12 {
		t.Fatalf("Quad(3) = %d, want 12", got)
	}
}

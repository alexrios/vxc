package app_test

import (
	"testing"

	"example.com/fx/app"
)

func TestVolume(t *testing.T) {
	if got := app.Volume(2); got != 9 {
		t.Fatalf("Volume(2) = %d, want 9", got)
	}
}

func TestArea(t *testing.T) {
	if got := app.Area(2, 3); got != 36 {
		t.Fatalf("Area(2, 3) = %d, want 36", got)
	}
}

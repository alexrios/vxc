package blind

import (
	"os"
	"testing"
)

func TestCovered(t *testing.T) {
	if Covered(1) != 2 {
		t.Fatal("Covered")
	}
}

func TestExitsWithoutAProfile(t *testing.T) {
	os.Exit(3)
}

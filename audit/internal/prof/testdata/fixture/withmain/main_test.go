package withmain

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	os.Exit(m.Run())
}

func TestDouble(t *testing.T) {
	for i := range 5 {
		if Double(i) != 2*i {
			t.Fatal("bad")
		}
	}
}

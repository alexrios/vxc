package bad

import "testing"

func TestDouble(t *testing.T) {
	if Double(2) != missing {
		t.Fatal("Double")
	}
}

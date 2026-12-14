package slowlit

import "testing"

func TestHasPrefix(t *testing.T) {
	for i := 0; i < 20000; i++ {
		if !HasPrefix("abcdef") || HasPrefix("xabc") {
			t.Fatal("unexpected result")
		}
	}
}

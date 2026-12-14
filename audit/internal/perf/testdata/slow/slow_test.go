package slow

import "testing"

func TestValid(t *testing.T) {
	for i := 0; i < 20000; i++ {
		if !Valid("abc12") || Valid("ABC") {
			t.Fatal("unexpected result")
		}
	}
}

func TestOther(t *testing.T) {
	if Valid("") {
		t.Fatal("empty is not valid")
	}
}

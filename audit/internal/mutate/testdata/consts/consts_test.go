package consts

import "testing"

func TestBytes(t *testing.T) {
	if Bytes(1) != 33 {
		t.Fatal("bytes")
	}
	if Name() != "ab" {
		t.Fatal("name")
	}
}

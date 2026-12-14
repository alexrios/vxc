package freshkill

import (
	"testing"
	"time"
)

func TestAPrime(t *testing.T) {
	time.Sleep(30 * time.Millisecond)
	Prime()
}

func TestKiller(t *testing.T) {
	Stamp()
	if Mark() && Mark() {
		t.Fatal("a second mark must not be first")
	}
}

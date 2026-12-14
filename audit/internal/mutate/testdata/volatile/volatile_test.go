package volatile

import (
	"math/rand"
	"testing"
	"time"
)

func TestSeededAndSleeping(t *testing.T) {
	time.Sleep(time.Nanosecond)
	r := rand.New(rand.NewSource(1))
	x := r.Intn(10) + 1
	if Double(x) != 2*x {
		t.Fatal("double")
	}
	if Max(3, 1) != 3 {
		t.Fatal("max")
	}
}

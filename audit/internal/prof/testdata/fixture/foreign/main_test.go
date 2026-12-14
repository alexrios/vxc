package foreign

import (
	"os"
	"testing"
	"time"
)

func runAll(m *testing.M) int {
	code := m.Run()
	time.Sleep(30 * time.Millisecond)
	return code
}

func TestMain(m *testing.M) {
	os.Exit(runAll(m))
}

func TestTriple(t *testing.T) {
	for i := range 5 {
		if Triple(i) != 3*i {
			t.Fatal("bad")
		}
	}
}

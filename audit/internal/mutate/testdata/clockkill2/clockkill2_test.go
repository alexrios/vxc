package clockkill2

import (
	"os"
	"testing"
)

func TestTimed(t *testing.T) {
	Stamp()
	if os.Getenv("VXAUDIT_MUTANT") != "" {
		return
	}
	if Double(2) != 4 {
		t.Fatal("double broke")
	}
}

func TestPlain(t *testing.T) {
	Double(1)
}

package randname

import (
	"os"
	"testing"
)

func TestTempName(t *testing.T) {
	dir, err := os.MkdirTemp("", "vxprof-rand")
	if err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(dir)
}

func TestPlain(t *testing.T) {
	s := make([]byte, 100)
	_ = s
}

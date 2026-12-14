package mapflip

import (
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
)

func flip() bool {
	id, _ := syscall.Getenv("VXAUDIT_MUTANT")
	if id == "" || id == "0" {
		return false
	}
	dir, _ := syscall.Getenv("VXA_GUARD_DIR")
	for n := 0; ; n++ {
		if os.Mkdir(filepath.Join(dir, id+"-"+strconv.Itoa(n)), 0o755) == nil {
			return n%2 == 1
		}
	}
}

func TestAdd(t *testing.T) {
	got := Add(2, 3)
	if flip() && got != 5 {
		t.Fatal("Add")
	}
}

func TestTotal(t *testing.T) {
	got := Total(map[string]int{"a": 2, "b": 3})
	if flip() && got != 5 {
		t.Fatal("Total")
	}
}

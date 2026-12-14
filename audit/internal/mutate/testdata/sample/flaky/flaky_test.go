package flaky

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func bump(t *testing.T, name string) int {
	t.Helper()
	dir := os.Getenv("FLAKY_DIR")
	if dir == "" {
		return 0
	}
	path := filepath.Join(dir, name)
	data, _ := os.ReadFile(path)
	n, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	n++
	if err := os.WriteFile(path, []byte(strconv.Itoa(n)), 0o644); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestStableFailsOnFifthRun(t *testing.T) {
	Stable()
	if bump(t, "stable") == 5 {
		t.Fatal("fifth run fails")
	}
}

func TestOtherFailsOnFirstRun(t *testing.T) {
	Other()
	if bump(t, "other") == 1 {
		t.Fatal("first run fails")
	}
}

func TestDouble(t *testing.T) {
	if Double(2) != 4 {
		t.Fatal("Double(2) != 4")
	}
}

package plain

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestDoubleFailsOnTheThirdMutatedRun(t *testing.T) {
	got := Double(2)
	if os.Getenv("VXAUDIT_MUTANT") == "0" || got == 4 {
		return
	}
	path := filepath.Join(os.Getenv("THIRDKILL_DIR"), "plain-"+os.Getenv("VXAUDIT_MUTANT"))
	data, _ := os.ReadFile(path)
	n, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	n++
	if err := os.WriteFile(path, []byte(strconv.Itoa(n)), 0o644); err != nil {
		t.Fatal(err)
	}
	if n >= 3 {
		t.Fatal("third mutated run fails")
	}
}

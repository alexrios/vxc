package unstable

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestDoubleFailsAfterTheFirstMutatedRun(t *testing.T) {
	got := Double(2)
	if os.Getenv("VXAUDIT_MUTANT") == "0" || got == 4 {
		return
	}
	path := filepath.Join(os.Getenv("UNSTABLE_DIR"), "count-"+os.Getenv("VXAUDIT_MUTANT"))
	data, _ := os.ReadFile(path)
	n, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	n++
	if err := os.WriteFile(path, []byte(strconv.Itoa(n)), 0o644); err != nil {
		t.Fatal(err)
	}
	if n >= 2 {
		t.Fatal("every run after the first fails")
	}
}

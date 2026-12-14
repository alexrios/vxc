package covflip

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestOneBranchPerRun(t *testing.T) {
	path := filepath.Join(os.Getenv("COVFLIP_DIR"), "count")
	data, _ := os.ReadFile(path)
	n, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	n++
	if err := os.WriteFile(path, []byte(strconv.Itoa(n)), 0o644); err != nil {
		t.Fatal(err)
	}
	if n%2 == 1 {
		_ = A()
		return
	}
	_ = B()
}

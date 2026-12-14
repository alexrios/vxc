package lines_test

import (
	"go/build"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNoticeCarriesTheWholeLicenseOfDst(t *testing.T) {
	gomodcache := os.Getenv("GOMODCACHE")
	if gomodcache == "" {
		gomodcache = filepath.Join(build.Default.GOPATH, "pkg", "mod")
	}
	license, err := os.ReadFile(filepath.Join(gomodcache, "github.com", "dave", "dst@v0.28.0", "LICENSE"))
	if err != nil {
		t.Fatalf("%v: go mod download github.com/dave/dst@v0.28.0", err)
	}
	notice, err := os.ReadFile(filepath.Join("..", "..", "..", "NOTICE"))
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(license)) {
		if line = strings.TrimSpace(line); line != "" && !strings.Contains(string(notice), line) {
			t.Errorf("NOTICE misses this line of the LICENSE of github.com/dave/dst, which every release archive must carry: %s", line)
		}
	}
}

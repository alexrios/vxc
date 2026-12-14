package findings_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/lint/typed"
	"github.com/versatile-sh/vxc/lint/typed/internal/oracletest"
)

func TestPortedS1019SkipsTheMapTestsOfTheRuntimeLikeTheHostedOne(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":        "module runtime_test\n\ngo 1.21\n",
		"x.go":          "package x\n",
		"map_test.go":   "package x\n\nfunc Skipped(n int) { _ = make([]int, n, n) }\n",
		"other_test.go": "package x\n\nfunc Reported(n int) { _ = make([]int, n, n) }\n",
	}
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	verdicts, _ := oracletest.Compare(t, dir, typed.GoList{}, oracletest.Ported())
	v := verdicts["S1019"]
	for _, d := range v.Diffs {
		t.Error(d)
	}
	var reported, skipped bool
	for _, h := range v.Hosted {
		reported = reported || strings.Contains(h, "other_test.go")
		skipped = skipped || strings.Contains(h, "map_test.go")
	}
	if !reported || skipped {
		t.Errorf("the hosted S1019 should report other_test.go and skip map_test.go, got %q", v.Hosted)
	}
}

package mutate

import (
	"path/filepath"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

func TestConstDeclarationsAreMutatedOneBuildEach(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/consts")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(t.Context(), root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(t.Context(), Options{Root: root, Jobs: 1, Selection: "cover", Operators: "arith"}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	status := map[string]report.Status{}
	for _, m := range res.Mutants {
		status[m.Function+" -> "+m.Replacement] = m.Status
	}
	if got := status["const 4 * 8 -> 4 / 8"]; got != report.Killed {
		t.Errorf("Size mutant = %q, want killed (all: %v)", got, status)
	}
	if got := status["const 10 - 3 -> 10 + 3"]; got != report.Survived {
		t.Errorf("Spare mutant = %q, want survived (all: %v)", got, status)
	}
	if _, ok := status["const 5 * 0 -> 5 / 0"]; ok {
		t.Errorf("a constant division by zero does not compile and must be dropped, got %v", status)
	}
	if res.Packages[0].Rebuilt != 2 {
		t.Errorf("Rebuilt = %d, want 2 (all: %v)", res.Packages[0].Rebuilt, status)
	}
	if res.Dropped < 1 {
		t.Errorf("Dropped = %d, want the non-compiling constant mutant counted", res.Dropped)
	}
	found := false
	for _, d := range res.DroppedAt {
		found = found || d.File == "consts.go" && d.Line == 6 && d.Operator == "arith"
	}
	if !found {
		t.Errorf("DroppedAt = %+v, want consts.go:6 arith", res.DroppedAt)
	}
}

func TestConstOnlyPackageIsStillMutated(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/constonly")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(t.Context(), root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(t.Context(), Options{Root: root, Jobs: 1, Selection: "cover", Operators: "arith"}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Packages) == 0 || res.Packages[0].Rebuilt < 1 {
		t.Fatalf("iota expression not generated: %+v", res.Packages)
	}
}

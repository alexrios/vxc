package mutate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

func TestOrderDependentFindingNamesProvider(t *testing.T) {
	dir := t.TempDir()
	src := "package p\n\nimport \"testing\"\n\nfunc TestProvider(t *testing.T) {}\n\nfunc TestDependent(t *testing.T) {}\n"
	if err := os.WriteFile(filepath.Join(dir, "p_test.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	pkgs := []golist.Package{{ImportPath: "p", Dir: dir, TestGoFiles: []string{"p_test.go"}}}
	m := &report.Mutation{Prune: &report.Prune{OrderDependent: []report.OrderDependent{
		{Package: "p", Test: "TestDependent", Providers: []string{"TestProvider"}, AloneFails: true, Evidence: "fails alone"},
	}}}
	got := OrderDependentFindings(dir, pkgs, m)
	if len(got) != 1 {
		t.Fatalf("findings = %+v", got)
	}
	f := got[0]
	if f.Rule != "VXA009" || f.Test != "TestDependent" || f.File != "p_test.go" || f.Line != 7 || f.Evidence != "fails alone" || f.Message == "" {
		t.Errorf("finding = %+v", f)
	}
	if !strings.Contains(f.Message, "TestProvider") {
		t.Errorf("message = %q", f.Message)
	}
}

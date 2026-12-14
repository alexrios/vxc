package mutate

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

func runFixture(t *testing.T, dir string, patterns ...string) *report.Mutation {
	t.Helper()
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs(filepath.Join("testdata", dir))
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(context.Background(), root, patterns)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), Options{Root: root, Jobs: 2, Selection: "cover", Operators: "all"}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestShadowedZeroReturnNamesStillBuild(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	res := runFixture(t, "shadow/v2", ".")
	if pr := res.Packages[0]; pr.Skipped != "" || len(pr.Errors) > 0 {
		t.Fatalf("package = %+v", pr)
	}
	if res.NoVerdict != 0 {
		t.Errorf("no verdict = %d", res.NoVerdict)
	}
	for _, m := range res.Mutants {
		if m.Status == report.CompileError || m.Status == report.Skipped {
			t.Errorf("%s:%d %s %s has no verdict", m.File, m.Line, m.Operator, m.Status)
		}
	}
	if len(find(res, "Rewrite", engine.Extreme)) != 1 || find(res, "Rewrite", engine.Extreme)[0].Status != report.Killed {
		t.Errorf("extreme mutant of Rewrite = %+v", find(res, "Rewrite", engine.Extreme))
	}
}

func TestBrokenTestBuildIsAnErrorNotASilentZero(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	res := runFixture(t, "broken", "./...")
	byPath := map[string]report.PackageResult{}
	for _, pr := range res.Packages {
		byPath[pr.Path] = pr
	}
	bad, good := byPath["example.com/broken/bad"], byPath["example.com/broken/good"]
	if len(bad.Errors) != 1 {
		t.Fatalf("bad errors = %v", bad.Errors)
	}
	if len(good.Errors) != 0 {
		t.Errorf("good errors = %v", good.Errors)
	}
	want := 0
	for _, m := range res.Mutants {
		if m.Package == bad.Path && (m.Status == report.CompileError || m.Status == report.Skipped) {
			want++
		}
	}
	if want == 0 || res.NoVerdict < want {
		t.Errorf("no verdict = %d, bad package mutants without verdict = %d", res.NoVerdict, want)
	}
}

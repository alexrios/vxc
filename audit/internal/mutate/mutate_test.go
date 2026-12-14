package mutate

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

func TestRunSample(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/sample")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pkgs, err := golist.Load(ctx, root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	res, err := Run(ctx, Options{Root: root, Jobs: 2, Matrix: true, Selection: "cover"}, pkgs)
	t.Logf("Run wall: %s", time.Since(start))
	if err != nil {
		t.Fatal(err)
	}
	if res.Operator != "extreme" || res.Selection != "cover" || !res.Matrix {
		t.Fatalf("header = %+v", res)
	}
	status := map[string]report.Status{}
	for _, m := range res.Mutants {
		status[m.Function] = m.Status
		if m.File != "sample.go" {
			t.Errorf("mutant file = %q, want sample.go", m.File)
		}
	}
	want := map[string]report.Status{"Add": report.Killed, "Clamp": report.Survived, "Unused": report.NotCovered}
	for fn, st := range want {
		if status[fn] != st {
			t.Errorf("%s = %q, want %q (all: %v)", fn, status[fn], st, status)
		}
	}
	if len(res.Packages) != 1 || res.Packages[0].Builds != 2 || res.Packages[0].Skipped != "" {
		t.Errorf("package result = %+v", res.Packages)
	}
	subsumed := map[string][]string{}
	for _, c := range res.Candidates {
		subsumed[c.Test] = c.Subsumed
	}
	if !slices.Equal(subsumed["TestAdd"], []string{"TestAddAgain"}) || !slices.Equal(subsumed["TestAddAgain"], []string{"TestAdd"}) {
		t.Errorf("candidates = %+v", res.Candidates)
	}
	if _, ok := subsumed["TestClamp"]; !ok {
		t.Errorf("TestClamp should be a candidate: %+v", res.Candidates)
	}
}

func TestNormalizeRejectsSelection(t *testing.T) {
	if _, err := normalize(Options{Root: ".", Selection: "some"}); err == nil {
		t.Fatal("want error")
	}
}

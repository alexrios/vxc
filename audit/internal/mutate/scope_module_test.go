package mutate

import (
	"context"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

func runXpkg(t *testing.T, opts Options) *report.Mutation {
	t.Helper()
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/xpkg")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(context.Background(), root, []string{"./..."})
	if err != nil {
		t.Fatal(err)
	}
	opts.Root, opts.Jobs, opts.Selection = root, 2, "cover"
	res, err := Run(context.Background(), opts, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestScopePackageMisreportsCrossPackageTests(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	got := statusByFunction(runXpkg(t, Options{Scope: "package"}))
	want := map[string]report.Status{"Double": report.NotCovered, "Tag": report.NotCovered, "Unused": report.NotCovered, "Sum": report.Killed}
	if !maps.Equal(got, want) {
		t.Errorf("package scope = %v, want %v", got, want)
	}
}

func TestScopeModuleSeesCrossPackageTests(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	res := runXpkg(t, Options{Matrix: true, Oracle: 3})
	want := map[string]report.Status{"Double": report.Killed, "Tag": report.Survived, "Unused": report.NotCovered, "Sum": report.Killed}
	if got := statusByFunction(res); !maps.Equal(got, want) {
		t.Fatalf("module scope = %v, want %v", got, want)
	}
	for _, m := range res.Mutants {
		switch m.Function {
		case "Double":
			if !slices.Equal(m.KilledBy, []string{"example.com/xpkg/api.TestSum"}) {
				t.Errorf("Double killed by %v", m.KilledBy)
			}
		case "Sum":
			if !slices.Equal(m.KilledBy, []string{"TestSum"}) {
				t.Errorf("Sum killed by %v", m.KilledBy)
			}
		case "Tag":
			if m.Fix == nil || !slices.Contains(m.Covering, "example.com/xpkg/api.TestTagWeak") {
				t.Errorf("Tag = %+v", m)
			}
		}
	}
	if o := res.Oracle; o == nil || o.Checked != 3 || o.Disagree != 0 {
		t.Errorf("oracle = %+v", o)
	}
	builds := map[string]int{}
	for _, pr := range res.Packages {
		builds[filepath.Base(pr.Path)] = pr.Builds
	}
	if builds["util"] != 0 || builds["api"] != 2 {
		t.Errorf("builds = %v", builds)
	}
}

func TestScopeModulePruneAndCache(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	pruned := runXpkg(t, Options{Prune: true})
	if pr := pruned.Prune; pr == nil || !pr.Proven || pr.VerifiedMutants != 2 || pr.StillKilled != 2 {
		t.Fatalf("prune = %+v", pr)
	}
	opts := Options{CacheDir: t.TempDir()}
	first := runXpkg(t, opts)
	second := runXpkg(t, opts)
	if second.CacheHits != len(second.Mutants) || first.CacheHits != 0 {
		t.Errorf("cache hits = %d/%d of %d", first.CacheHits, second.CacheHits, len(second.Mutants))
	}
	for _, pr := range second.Packages {
		if pr.Builds != 0 || pr.Executions != 0 {
			t.Errorf("cached run built or executed: %+v", pr)
		}
	}
	if !slices.EqualFunc(first.Mutants, second.Mutants, func(a, b report.Mutant) bool {
		return a.Key == b.Key && a.Status == b.Status && slices.Equal(a.Covering, b.Covering) && slices.Equal(a.KilledBy, b.KilledBy)
	}) {
		t.Errorf("cached verdicts differ")
	}
}

func TestScopeModuleDiffMode(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git missing")
	}
	root := t.TempDir()
	copyTree(t, "testdata/xpkg", root)
	gitIn(t, root, "init", "-q")
	gitIn(t, root, "add", ".")
	gitIn(t, root, "commit", "-q", "-m", "fixture")
	edit(t, filepath.Join(root, "util", "util.go"), "return n * 2", "return 2 * n")
	t.Setenv("GOWORK", "off")
	pkgs, err := golist.Load(context.Background(), root, []string{"./..."})
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), Options{Root: root, Jobs: 2, Selection: "cover", Since: "HEAD"}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	if got := statusByFunction(res); !maps.Equal(got, map[string]report.Status{"Double": report.Killed}) {
		t.Errorf("diff mode mutated %v", got)
	}
}

func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

package prof

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/golist"
)

func countingLoader(t *testing.T) *int {
	t.Helper()
	calls := 0
	Environ = os.Environ
	t.Cleanup(func() { Environ = nil })
	real := loadPackages
	loadPackages = func(ctx context.Context, dir, tags string, patterns []string) ([]golist.Package, error) {
		calls++
		return real(ctx, dir, tags, patterns)
	}
	t.Cleanup(func() { loadPackages = real })
	return &calls
}

func TestPackageListIsReusedUntilASourceChanges(t *testing.T) {
	calls := countingLoader(t)
	root := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module cachefix\n\ngo 1.21\n")
	write("a.go", "package cachefix\n")
	write("a_test.go", "package cachefix\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n")
	o := Options{Root: root, Patterns: []string{"./..."}}
	for range 3 {
		pkgs, err := testedPackages(t.Context(), o)
		if err != nil || len(pkgs) != 1 {
			t.Fatalf("packages = %v, %v", pkgs, err)
		}
	}
	if *calls != 1 {
		t.Errorf("go list ran %d times for 3 identical runs, want 1", *calls)
	}
	write("b_test.go", "package cachefix\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) {}\n")
	pkgs, err := testedPackages(t.Context(), o)
	if err != nil || len(pkgs) != 1 || len(pkgs[0].TestGoFiles) != 2 {
		t.Fatalf("after adding a test file: %+v, %v", pkgs, err)
	}
	if *calls != 2 {
		t.Errorf("go list runs = %d after a source change, want 2", *calls)
	}
	o.Tags = "extra"
	if _, err := testedPackages(t.Context(), o); err != nil || *calls != 3 {
		t.Errorf("a different tag set must list again: calls = %d, err = %v", *calls, err)
	}
}

func TestPackageListSurvivesDirectoryChurn(t *testing.T) {
	calls := countingLoader(t)
	root := t.TempDir()
	for name, body := range map[string]string{
		"go.mod":    "module cachechurn\n\ngo 1.21\n",
		"a.go":      "package cachechurn\n",
		"a_test.go": "package cachechurn\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	o := Options{Root: root, Patterns: []string{"./..."}}
	for range 3 {
		if _, err := testedPackages(t.Context(), o); err != nil {
			t.Fatal(err)
		}
		scratch := filepath.Join(root, "scratch.txt")
		if err := os.WriteFile(scratch, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(scratch); err != nil {
			t.Fatal(err)
		}
	}
	if *calls != 1 {
		t.Errorf("go list ran %d times while only non-Go files came and went, want 1", *calls)
	}
}

func TestPackageListFromFindCarriesTestFiles(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"go.mod":    "module findfix\n\ngo 1.21\n",
		"a.go":      "package findfix\n",
		"a_test.go": "package findfix\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n",
		"x_test.go": "package findfix_test\n\nimport \"testing\"\n\nfunc TestX(t *testing.T) {}\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pkgs, err := testedPackages(t.Context(), Options{Root: root, Patterns: []string{"./..."}})
	if err != nil || len(pkgs) != 1 {
		t.Fatalf("packages = %v, %v", pkgs, err)
	}
	p := pkgs[0]
	if p.ImportPath != "findfix" || p.Dir == "" || len(p.TestGoFiles) != 1 || len(p.XTestGoFiles) != 1 {
		t.Errorf("package = %+v", p)
	}
}

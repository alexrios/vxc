package ci

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/selecttest"
)

func TestForcePlansSelectionWhereThePolicyWouldRunTheWholeSuite(t *testing.T) {
	t.Setenv("GOWORK", "off")
	dir := fixture(t, base)
	m, err := selecttest.Record(t.Context(), dir, []string{"./..."})
	if err != nil {
		t.Fatal(err)
	}
	opts := options(t, dir)
	if err := os.MkdirAll(opts.CacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := selecttest.Save(MapPath(opts.CacheDir), m); err != nil {
		t.Fatal(err)
	}
	write(t, dir, map[string]string{"c/c.go": "package c\n\nfunc One() int { return 2 - 1 }\n"})
	plain, err := makePlan(t, opts)
	if err != nil {
		t.Fatal(err)
	}
	if plain.Mode != ModeFull {
		t.Fatalf("mode %s, want the policy to run the whole tiny suite", plain.Mode)
	}
	opts.Force = true
	forced, err := makePlan(t, opts)
	if err != nil {
		t.Fatal(err)
	}
	if forced.Mode != ModeSelected || len(forced.Targets) != 1 || filepath.Base(forced.Targets[0].Package) != "c" {
		t.Fatalf("forced plan %s %v, want only package c selected", forced.Mode, forced.Targets)
	}
}

func TestPlanRunsThePatternThatDoesNotLoadSoItsFailureIsReportedLikeGoTest(t *testing.T) {
	t.Setenv("GOWORK", "off")
	dir := fixture(t, map[string]string{"x.go": "package x\n", "x_test.go": "package x\n\nimport \"testing\"\n\nfunc TestX(t *testing.T) {}\n"})
	opts := options(t, dir)
	opts.Force = true
	if err := os.MkdirAll(opts.CacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := selecttest.Save(MapPath(opts.CacheDir), selecttest.Map{Version: selecttest.MapVersion, Digests: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	write(t, dir, map[string]string{"README.md": "changed\n"})
	plan, err := makePlan(t, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Targets) != 1 || plan.Targets[0].Package != "./..." {
		t.Fatalf("plan %s %v, want the pattern that does not load as a target", plan.Mode, plan.Targets)
	}
}

func TestKeyOfAPackageIgnoresTheTestFilesOfItsDependencies(t *testing.T) {
	dir := fixture(t, base)
	opts := options(t, dir)
	keyOf := func() string {
		lst, err := load(t.Context(), opts)
		if err != nil {
			t.Fatal(err)
		}
		keys, err := lst.keys(t.Context(), opts, []string{"example.com/fx/b"})
		if err != nil {
			t.Fatal(err)
		}
		return keys["example.com/fx/b"]
	}
	before := keyOf()
	write(t, dir, map[string]string{"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {}\n"})
	if after := keyOf(); before == "" || after != before {
		t.Fatalf("key %q became %q after a dependency's test file changed", before, after)
	}
	write(t, dir, map[string]string{"a/a.go": "package a\n\nfunc Add(x, y int) int { return y + x }\n"})
	if changed := keyOf(); changed == before {
		t.Fatal("key did not change when a dependency's source changed")
	}
}

func TestPlanRunsAPackageWithoutTestsThatDoesNotLoadLikeGoTestDoes(t *testing.T) {
	t.Setenv("GOWORK", "off")
	files := map[string]string{}
	for k, v := range base {
		files[k] = v
	}
	files["web/web.go"] = "package web\n\nimport _ \"embed\"\n\n//go:embed dist\nvar assets string\n"
	files["cmd/d/d.go"] = "package main\n\nimport _ \"example.com/fx/web\"\n\nfunc main() {}\n"
	dir := fixture(t, files)
	m, err := selecttest.Record(t.Context(), dir, []string{"./..."})
	if err != nil {
		t.Fatal(err)
	}
	opts := options(t, dir)
	opts.Force = true
	if err := os.MkdirAll(opts.CacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := selecttest.Save(MapPath(opts.CacheDir), m); err != nil {
		t.Fatal(err)
	}
	write(t, dir, map[string]string{"c/c.go": "package c\n\nfunc One() int { return 2 - 1 }\n"})
	plan, err := makePlan(t, opts)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, tg := range plan.Targets {
		paths = append(paths, filepath.Base(tg.Package))
	}
	if !slices.Contains(paths, "c") || !slices.Contains(paths, "d") {
		t.Fatalf("plan %s targets %v, want c and the package that does not load", plan.Mode, paths)
	}
}

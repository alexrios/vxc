package main

import (
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/audit/report"
)

func TestNestedModulesListsOnlyModulesWithTests(t *testing.T) {
	root := t.TempDir()
	write := func(rel string) {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("package x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod")
	write("a_test.go")
	write("exp/go.mod")
	write("exp/sub/x_test.go")
	write("tools/go.mod")
	write("tools/main.go")
	write("testdata/fix/go.mod")
	write("testdata/fix/f_test.go")
	write("vendor/m/go.mod")
	write("vendor/m/m_test.go")
	got := nestedModules(root)
	want := []string{filepath.Join(root, "exp")}
	if len(got) != 1 || got[0] != want[0] {
		t.Fatalf("nestedModules = %v, want %v", got, want)
	}
}

func TestParseFlagsModules(t *testing.T) {
	o, err := parseFlags(nil, io.Discard)
	if err != nil || o.modules != modulesAll {
		t.Fatalf("default modules = %q, %v", o.modules, err)
	}
	if o, err = parseFlags([]string{"-modules", "root"}, io.Discard); err != nil || o.modules != modulesRoot {
		t.Fatalf("-modules root = %q, %v", o.modules, err)
	}
	if _, err = parseFlags([]string{"-modules", "some"}, io.Discard); err == nil {
		t.Error("unknown -modules value accepted")
	}
}

func TestPrefixPathsMakesNestedModuleFilesRootRelative(t *testing.T) {
	r := &report.Report{
		Findings: []report.Finding{{File: "a.go"}},
		Mutation: &report.Mutation{Mutants: []report.Mutant{{File: "a.go", Key: "a.go:3:cond:0"}}},
	}
	prefixPaths(r, "exp")
	if r.Findings[0].File != "exp/a.go" || r.Mutation.Mutants[0].File != "exp/a.go" || r.Mutation.Mutants[0].Key != "exp/a.go:3:cond:0" {
		t.Fatalf("paths not prefixed: %+v %+v", r.Findings[0], r.Mutation.Mutants[0])
	}
}

func TestNestedModulesKeepTheirStaticFindingsWhenTheBudgetIsSpent(t *testing.T) {
	if testing.Short() {
		t.Skip("lists packages with go list")
	}
	root := t.TempDir()
	write := func(rel, body string) {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	smelly := "package x\n\nimport \"testing\"\n\nfunc TestNothing(t *testing.T) {}\n"
	write("go.mod", "module example.com/root\n\ngo 1.22\n")
	write("a_test.go", smelly)
	write("exp/go.mod", "module example.com/exp\n\ngo 1.22\n")
	write("exp/x_test.go", smelly)
	t.Setenv("GOWORK", "off")
	whole, err := parseFlags(nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	full, err := analyzeModules(t.Context(), root, whole)
	if err != nil {
		t.Fatal(err)
	}
	spent := whole
	spent.budget, spent.deadline = time.Minute, time.Now().Add(-time.Second)
	got, err := analyzeModules(t.Context(), root, spent)
	if err != nil {
		t.Fatal(err)
	}
	if len(full.Findings) != 2 || len(got.Findings) != len(full.Findings) {
		t.Fatalf("findings with a spent budget = %d, without = %d, want the same 2", len(got.Findings), len(full.Findings))
	}
	if !got.Partial {
		t.Error("the report must stay partial when a module was not mutated")
	}
}

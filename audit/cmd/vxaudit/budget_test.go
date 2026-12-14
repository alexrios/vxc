package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

func TestBudgetGoTestOutputForMinutes(t *testing.T) {
	dir := t.TempDir()
	rep := fixtureReport()
	rep.Mutation.Mutants = []report.Mutant{{Package: "ex/p", KilledBy: []string{"TestA"}}}
	path := writeFixtureReport(t, dir, rep)
	var out, errOut bytes.Buffer
	if code := runBudget([]string{"-report", path, "-minutes", "1", "-format", "go-test"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if want := "go test -count=1 -run '^(TestA)$' ex/p\n"; out.String() != want {
		t.Fatalf("output = %q, want %q", out.String(), want)
	}
}

func TestBudgetListShowsCurveForPercent(t *testing.T) {
	dir := t.TempDir()
	rep := fixtureReport()
	rep.Mutation.Mutants = []report.Mutant{{Package: "ex/p", KilledBy: []string{"TestA"}}}
	path := writeFixtureReport(t, dir, rep)
	var out, errOut bytes.Buffer
	if code := runBudget([]string{"-report", path, "-percent", "50"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "wall_ms\ttests\tkilled%") {
		t.Fatalf("list output lacks curve:\n%s", out.String())
	}
}

func TestBudgetArgumentErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "none.json")
	cases := map[string][]string{
		"no report":        {"-minutes", "1"},
		"no budget":        {"-report", path},
		"both budgets":     {"-report", path, "-minutes", "1", "-percent", "5"},
		"unknown format":   {"-report", path, "-minutes", "1", "-format", "xml"},
		"no mutation pass": {"-report", writeFixtureReport(t, t.TempDir(), report.Report{}), "-minutes", "1"},
	}
	for name, args := range cases {
		var out, errOut bytes.Buffer
		if code := runBudget(args, &out, &errOut); code == 0 {
			t.Fatalf("%s: exit 0, want failure", name)
		}
	}
}

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/compat"
	"github.com/versatile-sh/vxc/audit/internal/migrate"
)

func suppressGorgon(t *testing.T, fixture string) compat.Gorgon {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module m\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join("testdata", "gorgon-suppress", fixture)
	inv, err := migrate.Invoke("gorgon", []string{"-config", cfg, "./..."}, migrate.InvokeOptions{Root: dir, Home: t.TempDir(), Env: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	g, err := compat.ParseGorgon(inv.Settings)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range inv.Suppress {
		g.Suppress = append(g.Suppress, compat.SuppressEntry{Location: e.Location, Operators: e.Operators})
	}
	g.Root = dir
	return g
}

func TestGorgonSuppressConfigFollowsThePeer(t *testing.T) {
	g := suppressGorgon(t, "gorgon.yml")
	if len(g.Suppress) != 3 {
		t.Fatalf("entries = %+v", g.Suppress)
	}
	file := "pkg/calc/calc.go"
	cases := []struct {
		name string
		m    compat.Mutant
		keep bool
	}{
		{"operator on the line", compat.Mutant{File: file, Line: 12, Column: 3, Operator: "arith"}, false},
		{"operator with another column", compat.Mutant{File: file, Line: 12, Column: 7, Operator: "arith"}, false},
		{"operator with the named column", compat.Mutant{File: file, Line: 12, Column: 9, Operator: "cond"}, false},
		{"operator with another column than named", compat.Mutant{File: file, Line: 12, Column: 10, Operator: "cond"}, true},
		{"operator not listed", compat.Mutant{File: file, Line: 12, Column: 3, Operator: "logic"}, true},
		{"every operator when none is listed", compat.Mutant{File: file, Line: 30, Column: 1, Operator: "boundary"}, false},
		{"unknown operator name silences nothing", compat.Mutant{File: file, Line: 40, Column: 1, Operator: "arith"}, true},
		{"other line", compat.Mutant{File: file, Line: 13, Column: 3, Operator: "arith"}, true},
		{"other file", compat.Mutant{File: "pkg/calc/other.go", Line: 12, Column: 3, Operator: "arith"}, true},
		{"absolute path of the same file", compat.Mutant{File: filepath.Join(g.Root, file), Line: 30, Column: 1, Operator: "cond"}, false},
	}
	for _, c := range cases {
		if got := g.Keeps(c.m); got != c.keep {
			t.Errorf("%s: Keeps = %v, want %v", c.name, got, c.keep)
		}
	}
}

func TestGorgonSuppressIsOneOfTheFilters(t *testing.T) {
	if !suppressGorgon(t, "gorgon.yml").Filtered() {
		t.Fatal("a suppress list must turn the filters on")
	}
}

func TestGorgonSuppressIsMigratedToWaivers(t *testing.T) {
	dir := t.TempDir()
	data, err := os.ReadFile(filepath.Join("testdata", "gorgon-suppress", "gorgon.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "gorgon.yml"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := migrate.Run(migrate.Options{Root: dir, From: "gorgon", Env: []string{}, Home: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"line: 12\n", "operator: arith-flip\n", "column: 9\n", "operator: cond\n", "line: 30\n"} {
		if !strings.Contains(res.Config, want) {
			t.Errorf("config lacks %q:\n%s", want, res.Config)
		}
	}
}

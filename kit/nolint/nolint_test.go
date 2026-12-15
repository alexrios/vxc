package nolint_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/kit/nolint"
	"github.com/versatile-sh/vxc/kit/port"
)

var rules = map[string]string{"bad": "forbid-call", "worse": "deny-import"}

func parse(t *testing.T, name string) (*token.FileSet, *ast.File, []byte) {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("testdata", name+".go.txt"))
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name+".go", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	return fset, f, src
}

func calls(fset *token.FileSet, f *ast.File) []port.Finding {
	var out []port.Finding
	declared := map[*ast.Ident]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			declared[n.Name] = true
		case *ast.Ident:
			if rules[n.Name] != "" && !declared[n] {
				out = append(out, port.Finding{Pos: fset.Position(n.Pos()), Rule: rules[n.Name]})
			}
		}
		return true
	})
	return out
}

func wanted(src []byte) []int {
	var out []int
	for i, line := range strings.Split(string(src), "\n") {
		if strings.Contains(line, "// want") {
			out = append(out, i+1)
		}
	}
	return out
}

func TestPlacement(t *testing.T) {
	for _, name := range []string{"placement", "groups", "file_level", "clause_switch", "clause_select"} {
		t.Run(name, func(t *testing.T) {
			fset, f, src := parse(t, name)
			var got []int
			for _, k := range nolint.Parse(fset, f).Suppress(calls(fset, f)) {
				got = append(got, k.Pos.Line)
			}
			if want := wanted(src); !slices.Equal(got, want) {
				t.Fatalf("surviving lines = %v, want %v", got, want)
			}
		})
	}
}

func TestJudgeNamesTheDirectivesThatSuppressedNothing(t *testing.T) {
	fset, f, src := parse(t, "unused")
	x := nolint.ParseSource(fset, f, src)
	x.Suppress(calls(fset, f))
	active := func(linter string) bool {
		return slices.Contains([]string{"forbid-call", "forbidigo", "deny-import", "no-init"}, linter)
	}
	var got []string
	for _, k := range x.Judge(nolint.Options{}, active, false) {
		got = append(got, k.Rule+" "+k.Message)
		if k.Pos.Filename != "unused.go" || k.Pos.Column == 0 {
			t.Errorf("bad position %v", k.Pos)
		}
	}
	want := []string{
		"nolint-unused directive `//nolint:no-init` is unused for linter \"no-init\"",
		"nolint-unused directive `//nolint:forbidigo,deny-import` is unused for linter \"deny-import\"",
		"nolint-unused directive `//nolint:no-init,no-init` is unused for linter \"no-init\"",
		"nolint-unused directive `//nolint:no-init,no-init` is unused for linter \"no-init\"",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("unused = %q, want %q", got, want)
	}
}

func TestDirectiveNamingTheReportedLinterIsCredited(t *testing.T) {
	src := []byte("package p\n\nfunc f() {\n\tprintln(1) //nolint:forbidigo\n}\n")
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "p.go", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	x := nolint.ParseSource(fset, f, src)
	found := []port.Finding{{Pos: token.Position{Filename: "p.go", Line: 4, Column: 2}, Rule: "forbidigo"}}
	if kept := x.Suppress(found); len(kept) != 0 {
		t.Fatalf("finding survived: %v", kept)
	}
	if got := x.Judge(nolint.Options{}, func(string) bool { return true }, true); len(got) != 0 {
		t.Fatalf("directive judged unused: %v", got)
	}
}

func TestSuppressMaskMatchesSuppressAndCreditsDirectives(t *testing.T) {
	fset, f, src := parse(t, "unused")
	found := calls(fset, f)
	x1 := nolint.ParseSource(fset, f, src)
	kept := x1.Suppress(found)

	x2 := nolint.ParseSource(fset, f, src)
	mask := x2.SuppressMask(found)
	if len(mask) != len(found) {
		t.Fatalf("mask len = %d, want %d", len(mask), len(found))
	}
	var fromMask []port.Finding
	for i, suppressed := range mask {
		if !suppressed {
			fromMask = append(fromMask, found[i])
		}
	}
	if !slices.Equal(fromMask, kept) {
		t.Fatalf("kept from mask = %v, want %v", fromMask, kept)
	}
	active := func(linter string) bool {
		return slices.Contains([]string{"forbid-call", "forbidigo", "deny-import", "no-init"}, linter)
	}
	u1 := x1.Judge(nolint.Options{}, active, false)
	u2 := x2.Judge(nolint.Options{}, active, false)
	if !slices.Equal(u1, u2) {
		t.Fatalf("unused after SuppressMask = %v, want %v", u2, u1)
	}
}

func TestSuppressMaskEmptyIndexReturnsFalseMask(t *testing.T) {
	src := []byte("package p\nfunc f() {}\n")
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "p.go", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	x := nolint.ParseSource(fset, f, src)
	found := []port.Finding{{Pos: token.Position{Filename: "p.go", Line: 2, Column: 1}, Rule: "forbidigo"}}
	mask := x.SuppressMask(found)
	if len(mask) != 1 || mask[0] {
		t.Fatalf("mask = %v, want [false]", mask)
	}
}

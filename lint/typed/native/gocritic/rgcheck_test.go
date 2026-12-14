package gocritic

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
)

func TestCutTailScansOnceAndKeepsFirstMatch(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "a.go", `package p
func f() {
	first = s[:i]
	other = s[:i]
	last = s[i+1:]
}
`, 0)
	if err != nil {
		t.Fatal(err)
	}
	list := file.Decls[0].(*ast.FuncDecl).Body.List
	k := cutCaps{s: ast.NewIdent("s"), i: ast.NewIdent("i")}
	stmts := append(list[:1:1], slices.Repeat(list[1:2], 100)...)
	calls := 0
	second := func(st ast.Stmt, k cutCaps) (cutCaps, bool) {
		calls++
		return cutSecond(st, k)
	}
	if _, _, ok := cutTail(stmts, 0, k, cutFirst, second); ok || calls != len(stmts)-1 {
		t.Fatalf("missing second slice: matched=%t, checked %d statements, want %d", ok, calls, len(stmts)-1)
	}
	got, end, ok := cutTail(append(stmts, list[2]), 0, k, cutFirst, cutSecond)
	if !ok || end != len(stmts) || got.x != list[0].(*ast.AssignStmt).Lhs[0] || got.y != list[2].(*ast.AssignStmt).Lhs[0] {
		t.Fatalf("wrong captures or end: %+v, %d, %t", got, end, ok)
	}
}

func TestRuleguardReadsAdjustedSourceOrPrintsTheNode(t *testing.T) {
	const src = "//line adjusted.go:42\npackage p\nfunc f(i int) {\n\ti   = i  +  1\n}\n"
	dir := t.TempDir()
	path := filepath.Join(dir, "a.go")
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		t.Fatal(err)
	}
	pass := &analysis.Pass{Fset: fset, ReadFile: func(string) ([]byte, error) { return []byte(src), nil }}
	stmt := file.Decls[0].(*ast.FuncDecl).Body.List[0]
	check := func(want string) {
		t.Helper()
		r := rgRun{pass: pass, file: file}
		checkAssignOp(&r, stmt)
		if len(r.reports) != 1 || r.reports[0].message != want {
			t.Errorf("assignOp reports %+v, want %q", r.reports, want)
		}
	}
	check("replace `i = i + 1` with `i++`")
	adjusted := strings.Replace(src, "i   = i  +  1", "i =   i +   1", 1)
	if err := os.WriteFile(filepath.Join(dir, "adjusted.go"), []byte(adjusted), 0o600); err != nil {
		t.Fatal(err)
	}
	check("replace `i =   i +   1` with `i++`")
}

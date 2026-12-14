package perf

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

const resolveFixture = `package p

import "strings"

type T struct{ f int }

var pkgVar = 1

func F(param string) {
	local := 2
	_ = local
	_ = strings.ToUpper(param)
	_ = len(param)
	_ = pkgVar
	_ = T{}.f
	_ = int(1)
	count := len(param)
	_ = count
}
`

func fixtureResolver(t *testing.T) (*ast.File, *resolver) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "p.go", resolveFixture, 0)
	if err != nil {
		t.Fatal(err)
	}
	return f, newResolver(fset, f)
}

func identNamed(f *ast.File, name string, nth int) *ast.Ident {
	var found *ast.Ident
	ast.Inspect(f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Name == name && found == nil {
			if nth == 0 {
				found = id
				return false
			}
			nth--
		}
		return true
	})
	return found
}

func TestResolverLocalIsOnlyWhatIsDeclaredInTheFile(t *testing.T) {
	f, rs := fixtureResolver(t)
	cases := []struct {
		name  string
		nth   int
		local bool
	}{
		{"param", 1, true},
		{"local", 1, true},
		{"pkgVar", 1, true},
		{"strings", 0, false},
		{"ToUpper", 0, false},
		{"len", 0, false},
		{"int", 0, false},
		{"f", 0, false},
	}
	for _, c := range cases {
		id := identNamed(f, c.name, c.nth)
		if id == nil {
			t.Fatalf("%s: no ident", c.name)
		}
		if got := rs.object(id) != nil; got != c.local {
			t.Errorf("%s: local=%v, want %v", c.name, got, c.local)
		}
	}
}

func TestResolverTiesUsesToTheirDeclaringNode(t *testing.T) {
	f, rs := fixtureResolver(t)
	if _, ok := rs.decl(identNamed(f, "param", 1)).(*ast.Field); !ok {
		t.Errorf("param decl is %T, want *ast.Field", rs.decl(identNamed(f, "param", 1)))
	}
	if _, ok := rs.decl(identNamed(f, "local", 1)).(*ast.AssignStmt); !ok {
		t.Errorf("local decl is %T, want *ast.AssignStmt", rs.decl(identNamed(f, "local", 1)))
	}
	if _, ok := rs.decl(identNamed(f, "pkgVar", 1)).(*ast.ValueSpec); !ok {
		t.Errorf("pkgVar decl is %T, want *ast.ValueSpec", rs.decl(identNamed(f, "pkgVar", 1)))
	}
	if rs.object(identNamed(f, "local", 0)) != rs.object(identNamed(f, "local", 1)) {
		t.Error("definition and use of local resolve to different objects")
	}
}

func TestResolverKindOfFollowsTheDeclaration(t *testing.T) {
	f, rs := fixtureResolver(t)
	cases := []struct {
		name string
		nth  int
		want kind
	}{
		{"param", 1, kindString},
		{"local", 1, kindInteger},
		{"count", 1, kindInteger},
		{"pkgVar", 1, kindInteger},
	}
	for _, c := range cases {
		id := identNamed(f, c.name, c.nth)
		if got := rs.kindOfExpr(id); got != c.want {
			t.Errorf("kindOfExpr(%s) = %v, want %v", c.name, got, c.want)
		}
	}
}

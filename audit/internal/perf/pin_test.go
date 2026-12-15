package perf

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type eagerNames struct {
	names    map[string]bool
	assigned map[string]bool
	idents   map[string]bool
}

func (s *eagerNames) collect(u *unit) {
	for _, imp := range u.file.Imports {
		if imp.Name != nil {
			s.names[imp.Name.Name] = true
		} else {
			s.names[pathBase(importPath(imp))] = true
		}
	}
	for _, d := range u.file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				s.names[d.Name.Name] = true
			}
		case *ast.GenDecl:
			for _, sp := range d.Specs {
				switch sp := sp.(type) {
				case *ast.ValueSpec:
					for _, n := range sp.Names {
						s.names[n.Name] = true
					}
				case *ast.TypeSpec:
					s.names[sp.Name.Name] = true
				}
			}
		}
	}
	ast.Inspect(u.file, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			s.idents[id.Name] = true
		}
		s.mark(u.resolver(), n)
		return true
	})
}

func (s *eagerNames) mark(rs *resolver, n ast.Node) {
	mark := func(e ast.Expr) {
		if id, ok := e.(*ast.Ident); ok {
			s.assigned[id.Name] = true
		}
	}
	switch n := n.(type) {
	case *ast.AssignStmt:
		for _, l := range n.Lhs {
			id, ok := l.(*ast.Ident)
			if ok && (n.Tok != token.DEFINE || (rs.object(id) != nil && rs.decl(id) != ast.Node(n))) {
				mark(id)
			}
		}
	case *ast.IncDecStmt:
		mark(n.X)
	case *ast.UnaryExpr:
		if n.Op == token.AND {
			mark(n.X)
		}
	case *ast.RangeStmt:
		if n.Tok == token.ASSIGN {
			mark(n.Key)
			if n.Value != nil {
				mark(n.Value)
			}
		}
	}
}

const rebound = `package p

import (
	"os"
	alias "strings"
)

type T struct{ F string }

var a, b = "x", 1

func f(c string) (d string) {
	a := "y"
	a, e := a+c, 2
	if a, g := "z", 3; g > e {
		_ = a
	}
	for a, e = range []int{1} {
		e++
	}
	h := &b
	switch i := any(h).(type) {
	case string:
		i += "s"
	}
	var j string
	var k, l = "a", os.Args
	j, k = alias.ToUpper(k), l[0]
	return j + d
}
`

func pinUnits(t *testing.T) []*unit {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fixtures, err := filepath.Glob("testdata/*/*.go")
	if err != nil || len(fixtures) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	sources := map[string]string{"rebound.go": rebound}
	for _, f := range append(files, fixtures...) {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		sources[f] = string(src)
	}
	var units []*unit
	for name, src := range sources {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		units = append(units, &unit{path: name, rel: name, src: []byte(src), fset: fset, file: f})
	}
	return units
}

func TestNamesOnDemandMatchTheEagerSets(t *testing.T) {
	units := pinUnits(t)
	sets := [][]*unit{units}
	for _, u := range units {
		sets = append(sets, []*unit{u})
	}
	for _, set := range sets {
		old := &eagerNames{names: map[string]bool{}, assigned: map[string]bool{}, idents: map[string]bool{}}
		for _, u := range set {
			old.collect(u)
		}
		s := &fileSet{units: set, assigned: map[string]bool{}}
		for name := range old.idents {
			if got := s.declares(name); got != old.names[name] {
				t.Errorf("%s: declares(%q) = %v, want %v", set[0].rel, name, got, old.names[name])
			}
			if got := s.reassigned(name); got != old.assigned[name] {
				t.Errorf("%s: reassigned(%q) = %v, want %v", set[0].rel, name, got, old.assigned[name])
			}
			if len(set) == 1 && !set[0].mentions(name) {
				t.Errorf("%s: mentions(%q) = false", set[0].rel, name)
			}
		}
	}
}

func TestOnlyQualifiesImpliesAnImportedPackage(t *testing.T) {
	cleared := 0
	for _, u := range pinUnits(t) {
		ast.Inspect(u.file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && u.onlyQualifies(id.Name) {
				cleared++
				if u.resolver().object(id) != nil {
					t.Errorf("%s: %s is declared in the file", u.rel, id.Name)
				}
			}
			return true
		})
	}
	if cleared == 0 {
		t.Fatal("no package name seen")
	}
}

func TestSkippedDeclarationsHoldNoFinding(t *testing.T) {
	found := 0
	for _, u := range pinUnits(t) {
		s := &fileSet{units: []*unit{u}, assigned: map[string]bool{}}
		w := &walker{u: u, s: s, covered: map[token.Pos]bool{}}
		w.run()
		full := &walker{u: u, s: s, covered: map[token.Pos]bool{}, fmtName: w.fmtName, filepathName: w.filepathName, regexpName: w.regexpName}
		full.inspect(u.file)
		if !reflect.DeepEqual(w.out, full.out) {
			t.Errorf("%s: %d findings, want %d", u.rel, len(w.out), len(full.out))
		}
		found += len(full.out)
	}
	if found == 0 {
		t.Fatal("no finding seen")
	}
}

func TestMayBeStringNeverMissesAStringDeclaration(t *testing.T) {
	found := 0
	for _, u := range pinUnits(t) {
		ast.Inspect(u.file, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				if _, str := u.resolver().stringDecl(id); str {
					found++
					if !u.mayBeString(id.Name) {
						t.Errorf("%s: %s is a string but was ruled out", u.rel, id.Name)
					}
				}
			}
			return true
		})
	}
	if found == 0 {
		t.Fatal("no string declaration seen")
	}
}

func TestLineOfMatchesSplit(t *testing.T) {
	for _, src := range []string{"package p\n", "package p", "\n\n package p \r\n\n", "//line x.go:900\npackage p\n", "//line x.go:1\n\n\npackage p\n"} {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, "p.go", src, 0)
		if err != nil {
			t.Fatal(err)
		}
		u := &unit{src: []byte(src), fset: fset, file: f}
		for off := range len(src) {
			pos := fset.File(f.Pos()).Pos(off)
			want := ""
			if lines, n := strings.Split(src, "\n"), fset.Position(pos).Line; n >= 1 && n <= len(lines) {
				want = strings.TrimSpace(lines[n-1])
			}
			if got := u.lineOf(pos); got != want {
				t.Errorf("lineOf(%q, %d) = %q, want %q", src, off, got, want)
			}
		}
	}
}

func TestBaselineBinaryIsBuiltOncePerDirectory(t *testing.T) {
	var b baseline
	first, err := b.build(t.Context(), fixtureDir(t, "slow"))
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	again, err := b.build(t.Context(), fixtureDir(t, "slow"))
	if err != nil || again != first {
		t.Fatalf("second build = %q, %v, want %q", again, err, first)
	}
	other, err := b.build(t.Context(), fixtureDir(t, "slowlit"))
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(other)
	if err != nil || bytes.Equal(before, after) {
		t.Fatalf("another directory reused the binary: %v", err)
	}
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Fatalf("the binary of the previous directory is still there: %v", err)
	}
	b.discard()
	if _, err := os.Stat(other); !os.IsNotExist(err) {
		t.Fatalf("discard left %s: %v", other, err)
	}
}

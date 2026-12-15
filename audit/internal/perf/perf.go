// Package perf finds performance bottlenecks in Go code from syntax alone and proves a fix by timing the tests with and without it.
package perf

import (
	"bytes"
	"cmp"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

type unit struct {
	path     string
	rel      string
	test     bool
	src      []byte
	fset     *token.FileSet
	file     *ast.File
	res      *resolver
	bindings map[string][]binding
	quals    map[string]bool
}

type binding struct {
	typ    ast.Expr
	values []ast.Expr
}

type fileSet struct {
	units    []*unit
	assigned map[string]bool
}

type entry struct {
	name string
	test bool
}

// Check parses the production and test files of pkgs and returns the performance findings, sorted by file, line, column and rule.
// Every rule is decided from syntax alone, so a finding never depends on type information.
func Check(root string, pkgs []golist.Package) ([]report.Finding, error) {
	all := []report.Finding{}
	for _, p := range pkgs {
		var inPkg, ext []entry
		for _, n := range p.GoFiles {
			inPkg = append(inPkg, entry{n, false})
		}
		for _, n := range p.TestGoFiles {
			inPkg = append(inPkg, entry{n, true})
		}
		for _, n := range p.XTestGoFiles {
			ext = append(ext, entry{n, true})
		}
		for _, es := range [][]entry{inPkg, ext} {
			found, err := checkSet(root, p.Dir, es)
			if err != nil {
				return nil, err
			}
			all = append(all, found...)
		}
	}
	slices.SortFunc(all, func(a, b report.Finding) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Column, b.Column), cmp.Compare(a.Rule, b.Rule))
	})
	return all, nil
}

func checkSet(root, dir string, es []entry) ([]report.Finding, error) {
	if len(es) == 0 {
		return nil, nil
	}
	s := &fileSet{assigned: map[string]bool{}}
	for _, e := range es {
		u, err := parseUnit(root, filepath.Join(dir, e.name), e.test)
		if err != nil {
			return nil, err
		}
		s.units = append(s.units, u)
	}
	var out []report.Finding
	for _, u := range s.units {
		w := &walker{u: u, s: s, covered: map[token.Pos]bool{}}
		w.run()
		out = append(out, w.out...)
	}
	return out, nil
}

func parseUnit(root, path string, test bool) (*unit, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("perf: read %s: %w", path, err)
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("perf: parse %s: %w", path, err)
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		rel = path
	}
	return &unit{path: path, rel: filepath.ToSlash(rel), test: test, src: src, fset: fset, file: f}, nil
}

func (u *unit) resolver() *resolver {
	if u.res == nil {
		u.res = newResolver(u.fset, u.file)
	}
	return u.res
}

func (u *unit) boundTo(name string, ok func(binding) bool) bool {
	if u.bindings == nil {
		u.bindings = map[string][]binding{}
		ast.Inspect(u.file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.ValueSpec:
				u.bind(n.Names, binding{n.Type, n.Values})
			case *ast.AssignStmt:
				if n.Tok == token.DEFINE {
					u.bind(identsOf(n.Lhs), binding{nil, n.Rhs})
				}
			}
			return true
		})
	}
	return slices.ContainsFunc(u.bindings[name], ok)
}

func (u *unit) bind(ids []*ast.Ident, b binding) {
	for _, id := range ids {
		u.bindings[id.Name] = append(u.bindings[id.Name], b)
	}
}

func (u *unit) mayBeString(name string) bool {
	return u.boundTo(name, func(b binding) bool {
		t, ok := b.typ.(*ast.Ident)
		return ok && t.Name == "string" || b.typ == nil && slices.ContainsFunc(b.values, isStringConst)
	})
}

func isStringConst(e ast.Expr) bool {
	_, ok := stringConst(e)
	return ok
}

func (u *unit) onlyQualifies(name string) bool {
	only, known := u.quals[name]
	if !known {
		only = true
		ast.Inspect(u.file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.ImportSpec:
				return false
			case *ast.SelectorExpr:
				_, leaf := n.X.(*ast.Ident)
				return only && !leaf
			case *ast.Ident:
				only = only && n.Name != name
			}
			return only
		})
		if u.quals == nil {
			u.quals = map[string]bool{}
		}
		u.quals[name] = only
	}
	return only
}

func (u *unit) mentions(name string) bool {
	found := false
	ast.Inspect(u.file, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		found = found || ok && id.Name == name
		return !found
	})
	return found
}

func (s *fileSet) declares(name string) bool {
	return slices.ContainsFunc(s.units, func(u *unit) bool { return u.declares(name) })
}

func (u *unit) declares(name string) bool {
	named := func(id *ast.Ident) bool { return id.Name == name }
	for _, imp := range u.file.Imports {
		if imp.Name != nil && named(imp.Name) || imp.Name == nil && pathBase(importPath(imp)) == name {
			return true
		}
	}
	for _, d := range u.file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil && named(d.Name) {
				return true
			}
		case *ast.GenDecl:
			for _, sp := range d.Specs {
				switch sp := sp.(type) {
				case *ast.ValueSpec:
					if slices.ContainsFunc(sp.Names, named) {
						return true
					}
				case *ast.TypeSpec:
					if named(sp.Name) {
						return true
					}
				}
			}
		}
	}
	return false
}

func (s *fileSet) reassigned(name string) bool {
	hit, known := s.assigned[name]
	if !known {
		hit = slices.ContainsFunc(s.units, func(u *unit) bool { return u.reassigns(name) })
		s.assigned[name] = hit
	}
	return hit
}

func (u *unit) reassigns(name string) bool {
	found := false
	ast.Inspect(u.file, func(n ast.Node) bool {
		found = found || u.marks(n, name)
		return !found
	})
	return found
}

func (u *unit) marks(n ast.Node, name string) bool {
	named := func(e ast.Expr) bool {
		id, ok := e.(*ast.Ident)
		return ok && id.Name == name
	}
	switch n := n.(type) {
	case *ast.AssignStmt:
		return slices.ContainsFunc(n.Lhs, func(l ast.Expr) bool {
			if !named(l) || n.Tok != token.DEFINE {
				return named(l)
			}
			id := l.(*ast.Ident)
			return u.resolver().object(id) != nil && u.resolver().decl(id) != ast.Node(n)
		})
	case *ast.IncDecStmt:
		return named(n.X)
	case *ast.UnaryExpr:
		return n.Op == token.AND && named(n.X)
	case *ast.RangeStmt:
		return n.Tok == token.ASSIGN && (named(n.Key) || named(n.Value))
	}
	return false
}

func importPath(imp *ast.ImportSpec) string {
	return strings.Trim(imp.Path.Value, "\"`")
}

func pathBase(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}

func (u *unit) importName(path string) string {
	for _, imp := range u.file.Imports {
		if importPath(imp) != path {
			continue
		}
		if imp.Name == nil {
			return pathBase(path)
		}
		if imp.Name.Name == "_" || imp.Name.Name == "." {
			return ""
		}
		return imp.Name.Name
	}
	return ""
}

func (u *unit) off(p token.Pos) int {
	return u.fset.Position(p).Offset
}

func (u *unit) text(from, to token.Pos) string {
	return string(u.src[u.off(from):u.off(to)])
}

func (u *unit) lineOf(p token.Pos) string {
	line := u.fset.Position(p).Line
	if line < 1 {
		return ""
	}
	rest := u.src
	for range line - 1 {
		i := bytes.IndexByte(rest, '\n')
		if i < 0 {
			return ""
		}
		rest = rest[i+1:]
	}
	text, _, _ := bytes.Cut(rest, []byte{'\n'})
	return string(bytes.TrimSpace(text))
}

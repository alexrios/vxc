// Package perf finds performance bottlenecks in Go code from syntax alone and proves a fix by timing the tests with and without it.
package perf

import (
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
	path   string
	rel    string
	test   bool
	src    []byte
	fset   *token.FileSet
	file   *ast.File
	idents map[string]bool
	res    *resolver
}

type fileSet struct {
	units    []*unit
	names    map[string]bool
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
	s := &fileSet{names: map[string]bool{}, assigned: map[string]bool{}}
	for _, e := range es {
		u, err := parseUnit(root, filepath.Join(dir, e.name), e.test)
		if err != nil {
			return nil, err
		}
		s.units = append(s.units, u)
		collectNames(s, u)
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
	f, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		return nil, fmt.Errorf("perf: parse %s: %w", path, err)
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		rel = path
	}
	u := &unit{path: path, rel: filepath.ToSlash(rel), test: test, src: src, fset: fset, file: f, idents: map[string]bool{}, res: newResolver(fset, f)}
	ast.Inspect(f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			u.idents[id.Name] = true
		}
		return true
	})
	return u, nil
}

func collectNames(s *fileSet, u *unit) {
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
		markAssigned(s, u.res, n)
		return true
	})
}

func markAssigned(s *fileSet, rs *resolver, n ast.Node) {
	mark := func(e ast.Expr) {
		if id, ok := e.(*ast.Ident); ok {
			s.assigned[id.Name] = true
		}
	}
	switch n := n.(type) {
	case *ast.AssignStmt:
		for _, l := range n.Lhs {
			id, ok := l.(*ast.Ident)
			if !ok {
				continue
			}
			if n.Tok != token.DEFINE || (rs.object(id) != nil && rs.decl(id) != ast.Node(n)) {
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
	lines := strings.Split(string(u.src), "\n")
	if line < 1 || line > len(lines) {
		return ""
	}
	return strings.TrimSpace(lines[line-1])
}

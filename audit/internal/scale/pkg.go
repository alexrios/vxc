package scale

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/golist"
)

type unit struct {
	abs     string
	rel     string
	test    bool
	src     []byte
	fset    *token.FileSet
	file    *ast.File
	imports map[string]string
}

type pkgInfo struct {
	pkg       golist.Package
	units     []*unit
	loopFuncs map[string]bool
	reachable map[string]bool
	edges     map[string]map[string]bool
	tests     []string
}

func loadPkg(root string, p golist.Package) (*pkgInfo, error) {
	info := &pkgInfo{pkg: p, loopFuncs: map[string]bool{}}
	add := func(name string, test bool) error {
		abs := filepath.Join(p.Dir, name)
		src, err := os.ReadFile(abs)
		if err != nil {
			return fmt.Errorf("scale: read %s: %w", abs, err)
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, abs, src, 0)
		if err != nil {
			return fmt.Errorf("scale: parse %s: %w", abs, err)
		}
		rel, err := filepath.Rel(root, abs)
		if err != nil {
			rel = abs
		}
		info.units = append(info.units, &unit{abs: abs, rel: filepath.ToSlash(rel), test: test, src: src, fset: fset, file: f, imports: importNames(f)})
		return nil
	}
	for _, n := range p.GoFiles {
		if err := add(n, false); err != nil {
			return nil, err
		}
	}
	for _, n := range p.TestGoFiles {
		if err := add(n, true); err != nil {
			return nil, err
		}
	}
	info.index()
	return info, nil
}

func importNames(f *ast.File) map[string]string {
	out := map[string]string{}
	for _, imp := range f.Imports {
		path := strings.Trim(imp.Path.Value, "\"`")
		name := path[strings.LastIndex(path, "/")+1:]
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if name == "_" || name == "." {
			continue
		}
		out[name] = path
	}
	return out
}

func (info *pkgInfo) index() {
	edges := map[string]map[string]bool{}
	decls := map[string]bool{}
	var roots []string
	for _, u := range info.units {
		for _, d := range u.file.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			decls[fd.Name.Name] = true
			if !u.test && hasLoop(fd.Body) {
				info.loopFuncs[fd.Name.Name] = true
			}
		}
	}
	for _, u := range info.units {
		for _, d := range u.file.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			name := fd.Name.Name
			if edges[name] == nil {
				edges[name] = map[string]bool{}
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.Ident:
					if decls[n.Name] {
						edges[name][n.Name] = true
					}
				case *ast.SelectorExpr:
					if decls[n.Sel.Name] {
						edges[name][n.Sel.Name] = true
					}
				}
				return true
			})
			if u.test {
				roots = append(roots, name)
				if strings.HasPrefix(name, "Test") && name != "TestMain" && fd.Recv == nil {
					info.tests = append(info.tests, name)
				}
			}
		}
	}
	info.edges = edges
	info.reachable = map[string]bool{}
	queue := roots
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if info.reachable[cur] {
			continue
		}
		info.reachable[cur] = true
		for next := range edges[cur] {
			queue = append(queue, next)
		}
	}
}

func hasLoop(body ast.Node) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.ForStmt, *ast.RangeStmt:
			found = true
		}
		return !found
	})
	return found
}

const testsPerTarget = 3

func (info *pkgInfo) reachingTests(targets map[string]bool) []string {
	callers := map[string][]string{}
	for from, tos := range info.edges {
		for to := range tos {
			callers[to] = append(callers[to], from)
		}
	}
	isTest := map[string]bool{}
	for _, t := range info.tests {
		isTest[t] = true
	}
	names := make([]string, 0, len(targets))
	for name := range targets {
		names = append(names, name)
	}
	slices.Sort(names)
	picked := map[string]bool{}
	for _, name := range names {
		seen := map[string]bool{name: true}
		queue := []string{name}
		found := 0
		for len(queue) > 0 && found < testsPerTarget {
			cur := queue[0]
			queue = queue[1:]
			if isTest[cur] {
				picked[cur] = true
				found++
			}
			next := callers[cur]
			slices.Sort(next)
			for _, c := range next {
				if !seen[c] {
					seen[c] = true
					queue = append(queue, c)
				}
			}
		}
	}
	out := make([]string, 0, len(picked))
	for t := range picked {
		out = append(out, t)
	}
	slices.Sort(out)
	return out
}

func (info *pkgInfo) loopy(fd *ast.FuncDecl) bool {
	if hasLoop(fd.Body) {
		return true
	}
	for callee := range info.edges[fd.Name.Name] {
		if info.loopFuncs[callee] && callee != fd.Name.Name {
			return true
		}
	}
	return false
}

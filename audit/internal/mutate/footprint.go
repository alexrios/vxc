package mutate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
)

var pureImports = map[string]bool{
	"bytes": true, "errors": true, "fmt": true, "math": true, "math/bits": true, "sort": true,
	"slices": true, "maps": true, "strconv": true, "strings": true, "unicode": true, "unicode/utf8": true,
	"encoding/hex": true, "encoding/binary": true, "encoding/json": true, "crypto/rand": true,
	"crypto/md5": true, "crypto/sha1": true, "crypto/sha256": true, "regexp": true, "testing": true,
	"time": true, "sync": true, "sync/atomic": true, "io": true, "reflect": true, "context": true,
}

var readOnlyCalls = map[string]bool{"net.Interfaces": true, "net.ParseMAC": true}

var impureMethods = map[string]bool{"Setenv": true, "Chdir": true, "Chmod": true, "Chtimes": true}

type fpNode struct {
	calls  []string
	writes map[string]bool
	isVar  bool
	impure bool
}

type fpSpan struct {
	from, to int
	key      string
}

type fpClosure struct {
	vars   map[string]bool
	writes map[string]bool
	impure bool
	reach  map[string]bool
}

type footprint struct {
	nodes     map[string]*fpNode
	spans     map[string][]fpSpan
	tests     map[string][]string
	initReach map[string]bool
	broken    bool
	mu        sync.Mutex
	memo      map[string]*fpClosure
}

func buildFootprint(pkgs []*pkgRun) *footprint {
	f := &footprint{nodes: map[string]*fpNode{}, spans: map[string][]fpSpan{}, tests: map[string][]string{}, memo: map[string]*fpClosure{}}
	local := map[string]bool{}
	for _, p := range pkgs {
		local[p.pkg.ImportPath] = true
	}
	fset := token.NewFileSet()
	add := func(pkgPath, dir string, files []string, inTest bool) {
		for _, name := range files {
			file, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
			if err != nil {
				f.broken = true
				continue
			}
			f.scanFile(file, fset, pkgPath, dir, name, local, inTest)
		}
	}
	for _, p := range pkgs {
		add(p.pkg.ImportPath, p.pkg.Dir, p.pkg.GoFiles, false)
		add(p.pkg.ImportPath, p.pkg.Dir, p.pkg.TestGoFiles, true)
		add(p.pkg.ImportPath+"_test", p.pkg.Dir, p.pkg.XTestGoFiles, true)
	}
	roots := []string{}
	for k, n := range f.nodes {
		base := k[strings.LastIndex(k, ".")+1:]
		if n.isVar || base == "init" || base == "TestMain" {
			roots = append(roots, k)
		}
	}
	f.initReach = f.reachFrom(roots).reach
	return f
}

func (f *footprint) nodeFor(key string) *fpNode {
	n := f.nodes[key]
	if n == nil {
		n = &fpNode{}
		f.nodes[key] = n
	}
	return n
}

func (f *footprint) scanFile(file *ast.File, fset *token.FileSet, pkgPath, dir, name string, local map[string]bool, inTest bool) {
	imports := map[string]string{}
	var localImports []string
	dot := false
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		alias := filepath.Base(path)
		if path == "math/rand/v2" {
			alias = "rand"
		}
		if spec.Name != nil {
			alias = spec.Name.Name
		}
		if alias == "." {
			dot = true
		}
		imports[alias] = path
		if local[path] {
			localImports = append(localImports, path)
		}
	}
	scan := func(n *fpNode, body ast.Node) {
		if dot {
			n.impure = true
		}
		ast.Inspect(body, func(x ast.Node) bool {
			switch v := x.(type) {
			case *ast.Ident:
				n.calls = append(n.calls, pkgPath+"."+v.Name)
			case *ast.SelectorExpr:
				if impureMethods[v.Sel.Name] {
					n.impure = true
				}
				if id, ok := v.X.(*ast.Ident); ok {
					if path, isPkg := imports[id.Name]; isPkg {
						switch {
						case local[path]:
							n.calls = append(n.calls, path+"."+v.Sel.Name)
						case !pureImports[path] && !readOnlyCalls[path+"."+v.Sel.Name]:
							n.impure = true
						}
						return true
					}
				}
				n.calls = append(n.calls, pkgPath+".*"+v.Sel.Name)
				for _, path := range localImports {
					n.calls = append(n.calls, path+".*"+v.Sel.Name)
				}
			case *ast.CallExpr:
				if sel, ok := v.Fun.(*ast.SelectorExpr); ok {
					if id, ok := sel.X.(*ast.Ident); ok && id.Name == "unsafe" {
						n.impure = true
					}
					n.markWritten(pkgPath, imports, local, sel.X)
				}
			case *ast.AssignStmt:
				if v.Tok != token.DEFINE {
					for _, t := range v.Lhs {
						n.markWritten(pkgPath, imports, local, t)
					}
				}
			case *ast.IncDecStmt:
				n.markWritten(pkgPath, imports, local, v.X)
			case *ast.UnaryExpr:
				if v.Op == token.AND {
					n.markWritten(pkgPath, imports, local, v.X)
				}
			}
			return true
		})
	}
	for _, d := range file.Decls {
		switch decl := d.(type) {
		case *ast.GenDecl:
			if decl.Tok != token.VAR {
				continue
			}
			for _, spec := range decl.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for _, nm := range vs.Names {
					n := f.nodeFor(pkgPath + "." + nm.Name)
					n.isVar = !isLock(vs.Type)
					for _, v := range vs.Values {
						scan(n, v)
					}
				}
			}
		case *ast.FuncDecl:
			if decl.Body == nil {
				continue
			}
			key := pkgPath + "." + decl.Name.Name
			if decl.Recv != nil {
				key = pkgPath + ".*" + decl.Name.Name
			}
			scan(f.nodeFor(key), decl.Body)
			spanKey := filepath.Join(dir, name)
			f.spans[spanKey] = append(f.spans[spanKey], fpSpan{from: fset.Position(decl.Pos()).Line, to: fset.Position(decl.End()).Line, key: key})
			if inTest && decl.Recv == nil && isRunnable(decl.Name.Name) {
				f.tests[pkgPath] = append(f.tests[pkgPath], decl.Name.Name)
			}
		}
	}
}

func isRunnable(name string) bool {
	for _, prefix := range []string{"Test", "Example", "Fuzz"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func (f *footprint) reachFrom(roots []string) *fpClosure {
	c := &fpClosure{vars: map[string]bool{}, writes: map[string]bool{}, reach: map[string]bool{}}
	queue := append([]string(nil), roots...)
	for len(queue) > 0 {
		k := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		if c.reach[k] {
			continue
		}
		n := f.nodes[k]
		if n == nil {
			continue
		}
		c.reach[k] = true
		if n.isVar {
			c.vars[k] = true
		}
		for w := range n.writes {
			c.writes[w] = true
		}
		if n.impure {
			c.impure = true
		}
		queue = append(queue, n.calls...)
	}
	return c
}

func (f *footprint) closureOf(pkgPath, name string) *fpClosure {
	key := pkgPath + "." + name
	f.mu.Lock()
	defer f.mu.Unlock()
	if c := f.memo[key]; c != nil {
		return c
	}
	c := f.reachFrom([]string{key, pkgPath + "_test." + name})
	if f.nodes[key] == nil && f.nodes[pkgPath+"_test."+name] == nil {
		c.impure = true
	}
	f.memo[key] = c
	return c
}

func (f *footprint) enclosing(pkgPath, dir, file string, line int) string {
	for _, s := range f.spans[filepath.Join(dir, filepath.Base(file))] {
		if line >= s.from && line <= s.to {
			return s.key
		}
	}
	return ""
}

func (f *footprint) independentTests(p *pkgRun, file string, line int, all []string, keep map[string]bool) []string {
	if f.broken {
		return nil
	}
	pkgPath := p.pkg.ImportPath
	site := f.enclosing(pkgPath, p.pkg.Dir, file, line)
	if site == "" || f.initReach[site] {
		return nil
	}
	if f.nodes[site] != nil && f.nodes[site].impure {
		return nil
	}
	pool := map[string]bool{}
	for _, n := range all {
		if !keep[n] {
			pool[n] = true
		}
	}
	for n := range pool {
		if f.closureOf(pkgPath, n).impure {
			delete(pool, n)
		}
	}
	listed := map[string]bool{}
	for _, n := range all {
		listed[n] = true
	}
	stays := map[string]bool{}
	for n := range listed {
		if !pool[n] {
			stays[n] = true
		}
	}
	for _, n := range f.tests[pkgPath] {
		if !listed[n] {
			stays[n] = true
		}
	}
	for _, n := range f.tests[pkgPath+"_test"] {
		if !listed[n] {
			stays[n] = true
		}
	}
	reach := f.reachFrom([]string{site})
	refs := map[string]bool{}
	writes := map[string]bool{}
	absorb := func(c *fpClosure) {
		for v := range c.vars {
			refs[v] = true
		}
		for w := range c.writes {
			writes[w] = true
		}
	}
	conflicts := func(c *fpClosure) bool {
		for v := range c.vars {
			if writes[v] {
				return true
			}
		}
		for w := range c.writes {
			if refs[w] {
				return true
			}
		}
		return false
	}
	absorb(reach)
	for n := range stays {
		absorb(f.closureOf(pkgPath, n))
	}
	for changed := true; changed; {
		changed = false
		for n := range pool {
			if c := f.closureOf(pkgPath, n); conflicts(c) {
				delete(pool, n)
				absorb(c)
				changed = true
			}
		}
	}
	out := make([]string, 0, len(pool))
	for n := range pool {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

func isLock(t ast.Expr) bool {
	sel, ok := t.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == "sync" && (sel.Sel.Name == "Mutex" || sel.Sel.Name == "RWMutex")
}

func (n *fpNode) write(key string) {
	if n.writes == nil {
		n.writes = map[string]bool{}
	}
	n.writes[key] = true
}

func (n *fpNode) markWritten(pkgPath string, imports map[string]string, local map[string]bool, target ast.Expr) {
	for {
		switch v := target.(type) {
		case *ast.Ident:
			n.write(pkgPath + "." + v.Name)
			return
		case *ast.IndexExpr:
			target = v.X
		case *ast.SelectorExpr:
			if id, ok := v.X.(*ast.Ident); ok {
				if path, isPkg := imports[id.Name]; isPkg {
					if local[path] {
						n.write(path + "." + v.Sel.Name)
					}
					return
				}
			}
			target = v.X
		case *ast.StarExpr:
			target = v.X
		case *ast.ParenExpr:
			target = v.X
		case *ast.SliceExpr:
			target = v.X
		default:
			return
		}
	}
}

package mutate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
)

var nondeterministicSelectors = map[string]func(name string) bool{
	"time": func(n string) bool {
		switch n {
		case "Sleep", "After", "AfterFunc", "Tick", "NewTimer", "NewTicker":
			return true
		}
		return false
	},
	"sync": func(n string) bool { return n == "WaitGroup" },
	"net": func(n string) bool {
		return strings.HasPrefix(n, "Listen") || strings.HasPrefix(n, "Dial")
	},
	"math/rand":    everySelector,
	"math/rand/v2": everySelector,
	"net/http":     everySelector,
	"os/exec":      everySelector,
}

func everySelector(string) bool { return true }

var environmentReaders = map[string]bool{
	"ReadFile": true, "Stat": true, "Lstat": true, "ReadDir": true, "Open": true, "OpenFile": true,
	"Getenv": true, "LookupEnv": true, "Environ": true,
}

func readsOutsideTestdata(path, name string, args []ast.Expr) bool {
	if (path != "os" && path != "io/ioutil") || !environmentReaders[name] {
		return false
	}
	for _, a := range args {
		inside := false
		ast.Inspect(a, func(x ast.Node) bool {
			if lit, ok := x.(*ast.BasicLit); ok && lit.Kind == token.STRING && strings.Contains(lit.Value, "testdata") {
				inside = true
			}
			return !inside
		})
		if inside {
			return false
		}
	}
	return true
}

func scanClockVars(gd *ast.GenDecl, pkgPath string, imports map[string]string, nodes map[string]*riskNode) {
	for _, spec := range gd.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		reads := false
		for _, v := range vs.Values {
			ast.Inspect(v, func(x ast.Node) bool {
				if sel, ok := x.(*ast.SelectorExpr); ok {
					if id, ok := sel.X.(*ast.Ident); ok && imports[id.Name] == "time" && readsClock(sel.Sel.Name) {
						reads = true
					}
				}
				return !reads
			})
		}
		if !reads {
			continue
		}
		for _, name := range vs.Names {
			key := pkgPath + "." + name.Name
			if nodes[key] == nil {
				nodes[key] = &riskNode{}
			}
			nodes[key].clock = true
		}
	}
}

func readsClock(name string) bool {
	return name == "Now" || name == "Since" || name == "Until"
}

type riskGraph struct {
	risky map[string]bool
	why   map[string]string
	clock map[string]bool
}

type riskNode struct {
	clock  bool
	direct bool
	cause  string
	calls  []string
}

func (n *riskNode) mark(cause string) {
	if !n.direct {
		n.direct, n.cause = true, cause
	}
}

func (g *riskGraph) clockTest(id testID) bool {
	return g.clock[id.Pkg+"."+id.Name] || g.clock[id.Pkg+"_test."+id.Name]
}

func (g *riskGraph) randomTest(id testID) bool {
	for _, k := range []string{id.Pkg + "." + id.Name, id.Pkg + "_test." + id.Name} {
		if why := g.why[k]; strings.HasPrefix(why, "math/rand") || strings.HasPrefix(why, "crypto/rand") {
			return true
		}
	}
	return false
}

func (g *riskGraph) test(id testID) bool {
	return g.risky[id.Pkg+"."+id.Name] || g.risky[id.Pkg+"_test."+id.Name]
}

func buildRiskGraph(pkgs []*pkgRun) *riskGraph {
	return buildGraph(pkgs, nondeterministicSelectors, false, nil)
}

var clockSelectors = map[string]func(name string) bool{
	"time": func(n string) bool { return n == "Now" || n == "Since" || n == "Until" },
}

func buildClockGraph(pkgs []*pkgRun) *riskGraph {
	return buildGraph(pkgs, clockSelectors, true, nil)
}

func buildGraph(pkgs []*pkgRun, selectors map[string]func(name string) bool, vars bool, state map[string]bool) *riskGraph {
	local := map[string]bool{}
	for _, p := range pkgs {
		local[p.pkg.ImportPath] = true
	}
	nodes := map[string]*riskNode{}
	fset := token.NewFileSet()
	add := func(pkgPath, dir string, files []string, inTest bool) {
		for _, name := range files {
			f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
			if err != nil {
				continue
			}
			imports := map[string]string{}
			var localImports []string
			for _, spec := range f.Imports {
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
				imports[alias] = path
				if local[path] {
					localImports = append(localImports, path)
				}
			}
			for _, d := range f.Decls {
				if gd, ok := d.(*ast.GenDecl); ok && gd.Tok == token.VAR {
					if !vars {
						scanClockVars(gd, pkgPath, imports, nodes)
						continue
					}
					for _, spec := range gd.Specs {
						vs, ok := spec.(*ast.ValueSpec)
						if !ok {
							continue
						}
						for _, name := range vs.Names {
							key := pkgPath + "." + name.Name
							n := nodes[key]
							if n == nil {
								n = &riskNode{}
								nodes[key] = n
							}
							for _, v := range vs.Values {
								scanRisk(v, pkgPath, imports, local, localImports, inTest, n, selectors, state)
							}
						}
					}
					continue
				}
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				key := pkgPath + "." + fn.Name.Name
				if fn.Recv != nil {
					key = pkgPath + ".*" + fn.Name.Name
				}
				n := nodes[key]
				if n == nil {
					n = &riskNode{}
					nodes[key] = n
				}
				scanRisk(fn.Body, pkgPath, imports, local, localImports, inTest, n, selectors, state)
			}
		}
	}
	for _, p := range pkgs {
		add(p.pkg.ImportPath, p.pkg.Dir, p.pkg.GoFiles, false)
		add(p.pkg.ImportPath, p.pkg.Dir, p.pkg.TestGoFiles, true)
		add(p.pkg.ImportPath+"_test", p.pkg.Dir, p.pkg.XTestGoFiles, true)
	}
	g := &riskGraph{risky: map[string]bool{}, why: map[string]string{}, clock: map[string]bool{}}
	for k, n := range nodes {
		if n.direct {
			g.risky[k] = true
			g.why[k] = n.cause
		}
		if n.clock {
			g.clock[k] = true
		}
	}
	for changed := true; changed; {
		changed = false
		for k, n := range nodes {
			if g.clock[k] {
				continue
			}
			for _, c := range n.calls {
				if g.clock[c] {
					g.clock[k] = true
					changed = true
					break
				}
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for k, n := range nodes {
			if g.risky[k] {
				continue
			}
			for _, c := range n.calls {
				if g.risky[c] {
					g.risky[k] = true
					g.why[k] = g.why[c]
					changed = true
					break
				}
			}
		}
	}
	return g
}

func scanRisk(body ast.Node, pkgPath string, imports map[string]string, local map[string]bool, localImports []string, inTest bool, n *riskNode, selectors map[string]func(name string) bool, state map[string]bool) {
	ast.Inspect(body, func(x ast.Node) bool {
		switch v := x.(type) {
		case *ast.CallExpr:
			if sel, ok := v.Fun.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok && selectors["math/rand"] != nil && readsOutsideTestdata(imports[id.Name], sel.Sel.Name, v.Args) {
					n.mark(imports[id.Name] + "." + sel.Sel.Name)
				}
			}
		case *ast.GoStmt:
			if selectors["math/rand"] != nil {
				n.mark("go statement")
			}
		case *ast.SelectStmt:
			if selectors["math/rand"] != nil {
				n.mark("select statement")
			}
		case *ast.Ident:
			if state[pkgPath+"."+v.Name] {
				n.mark("state " + v.Name)
			}
			n.calls = append(n.calls, pkgPath+"."+v.Name)
		case *ast.SelectorExpr:
			if id, ok := v.X.(*ast.Ident); ok {
				if path, isPkg := imports[id.Name]; isPkg {
					switch {
					case path == "time" && readsClock(v.Sel.Name) && selectors["math/rand"] != nil:
						n.clock = true
					case path == "crypto/rand" && inTest && selectors["math/rand"] != nil:
						n.mark(path + "." + v.Sel.Name)
					case selectors[path] != nil:
						if selectors[path](v.Sel.Name) {
							n.mark(path + "." + v.Sel.Name)
						}
					case local[path]:
						n.calls = append(n.calls, path+"."+v.Sel.Name)
					}
					return true
				}
			}
			n.calls = append(n.calls, pkgPath+".*"+v.Sel.Name)
			for _, path := range localImports {
				n.calls = append(n.calls, path+".*"+v.Sel.Name)
			}
		}
		return true
	})
}

func (m *modRun) riskGraph() *riskGraph {
	m.riskOnce.Do(func() { m.risk = buildRiskGraph(m.pkgs) })
	return m.risk
}

func (m *modRun) footprint() *footprint {
	m.fpOnce.Do(func() { m.fp = buildFootprint(m.pkgs) })
	return m.fp
}

func (m *modRun) clockGraph() *riskGraph {
	m.clockOnce.Do(func() { m.clock = buildClockGraph(m.pkgs) })
	return m.clock
}

func (m *modRun) clockTest(id testID) bool {
	return m.clockGraph().test(id)
}

func (m *modRun) clockFunction(pkg, name string) bool {
	g := m.clockGraph()
	return g.risky[pkg+"."+name] || g.risky[pkg+".*"+name]
}

func (m *modRun) suspectTest(id testID) bool {
	if p := m.byPath[id.Pkg]; p != nil && p.nondet[id.Name] {
		return true
	}
	return m.riskGraph().test(id)
}

func (m *modRun) clockSuspect(id testID) bool {
	if m.suspectTest(id) {
		return true
	}
	p := m.byPath[id.Pkg]
	return p != nil && m.riskGraph().clockTest(id)
}

func (m *modRun) riskyTest(id testID) bool {
	p := m.byPath[id.Pkg]
	return p != nil && p.flakyTests[id.Name]
}

func (m *modRun) volatileTest(id testID) bool {
	return m.riskyTest(id) || m.riskGraph().test(id)
}

func buildStateGraph(pkgs []*pkgRun) *riskGraph {
	return buildGraph(pkgs, nil, true, writtenPackageVars(pkgs))
}

func writtenPackageVars(pkgs []*pkgRun) map[string]bool {
	written := map[string]bool{}
	fset := token.NewFileSet()
	for _, p := range pkgs {
		var files []*ast.File
		declared := map[string]bool{}
		for _, name := range p.pkg.GoFiles {
			f, err := parser.ParseFile(fset, filepath.Join(p.pkg.Dir, name), nil, 0)
			if err != nil {
				continue
			}
			files = append(files, f)
			for _, d := range f.Decls {
				if gen, ok := d.(*ast.GenDecl); ok && gen.Tok == token.VAR {
					for _, spec := range gen.Specs {
						if vs, ok := spec.(*ast.ValueSpec); ok {
							for _, n := range vs.Names {
								declared[n.Name] = true
							}
						}
					}
				}
			}
		}
		for _, f := range files {
			for _, d := range f.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Body == nil || fn.Name.Name == "init" {
					continue
				}
				ast.Inspect(fn.Body, func(x ast.Node) bool {
					var targets []ast.Expr
					switch v := x.(type) {
					case *ast.AssignStmt:
						if v.Tok != token.DEFINE {
							targets = v.Lhs
						}
					case *ast.IncDecStmt:
						targets = []ast.Expr{v.X}
					}
					for _, t := range targets {
						if id := rootIdent(t); id != nil && declared[id.Name] {
							written[p.pkg.ImportPath+"."+id.Name] = true
						}
					}
					return true
				})
			}
		}
	}
	return written
}

func rootIdent(e ast.Expr) *ast.Ident {
	for {
		switch v := e.(type) {
		case *ast.Ident:
			return v
		case *ast.IndexExpr:
			e = v.X
		case *ast.SelectorExpr:
			e = v.X
		case *ast.StarExpr:
			e = v.X
		case *ast.ParenExpr:
			e = v.X
		case *ast.SliceExpr:
			e = v.X
		default:
			return nil
		}
	}
}

func (m *modRun) stateTest(id testID) bool {
	m.stateOnce.Do(func() { m.state = buildStateGraph(m.pkgs) })
	return m.state.test(id)
}

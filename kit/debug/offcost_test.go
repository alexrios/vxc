package debug

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const debugImport = "github.com/versatile-sh/vxc/kit/debug"

var freeCalls = []string{"Enabled", "Begin", "NewCounter", "NewSpan", "Trace", "TakeTrace"}

var freeFuncs = []string{"len", "cap", "int", "int64", "uint64", "float64", "uint32", "int32", "bool", "string"}

func TestDebugCallsCostNothingOff(t *testing.T) {
	root := filepath.Join("..", "..")
	var found []string
	recordersOf := map[string]map[string]bool{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || d.Name() == "vendor" || d.Name() == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") {
			dir := filepath.Dir(p)
			if _, ok := recordersOf[dir]; !ok {
				recordersOf[dir] = packageRecorders(t, dir)
			}
			found = append(found, offCostFindings(t, p, recordersOf[dir])...)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range found {
		t.Error(f)
	}
}

func TestOffCostCheckCatchesAnArgumentBuiltWhileOff(t *testing.T) {
	dir := filepath.Join("testdata", "offcost")
	rec := packageRecorders(t, dir)
	bad := offCostFindings(t, filepath.Join(dir, "bad.go"), rec)
	if len(bad) != 7 {
		t.Errorf("bad.go: %d findings, want 7:\n%s", len(bad), strings.Join(bad, "\n"))
	}
	if good := offCostFindings(t, filepath.Join(dir, "good.go"), rec); len(good) != 0 {
		t.Errorf("good.go: unexpected findings:\n%s", strings.Join(good, "\n"))
	}
	split := filepath.Join(dir, "split")
	if use := offCostFindings(t, filepath.Join(split, "use.go"), packageRecorders(t, split)); len(use) != 1 {
		t.Errorf("split/use.go: %d findings on a counter declared in another file, want 1:\n%s", len(use), strings.Join(use, "\n"))
	}
}

func parseGo(t *testing.T, path string) (*ast.File, *token.FileSet, string) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	alias := ""
	for _, im := range f.Imports {
		if v, _ := strconv.Unquote(im.Path.Value); v == debugImport {
			alias = "debug"
			if im.Name != nil {
				alias = im.Name.Name
			}
		}
	}
	if alias == "_" {
		alias = ""
	}
	return f, fset, alias
}

func packageRecorders(t *testing.T, dir string) map[string]bool {
	t.Helper()
	recorders := map[string]bool{}
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range files {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		f, _, alias := parseGo(t, p)
		if alias == "" {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if vs, ok := n.(*ast.ValueSpec); ok {
				for i, v := range vs.Values {
					if c, ok := v.(*ast.CallExpr); ok && i < len(vs.Names) && isDebugCall(c, alias, "NewCounter", "NewSpan") {
						recorders[vs.Names[i].Name] = true
					}
				}
			}
			return true
		})
	}
	return recorders
}

func offCostFindings(t *testing.T, path string, recorders map[string]bool) []string {
	t.Helper()
	f, fset, alias := parseGo(t, path)
	if alias == "" && len(recorders) == 0 {
		return nil
	}
	var out []string
	var walk func(n ast.Node, guarded bool)
	walk = func(n ast.Node, guarded bool) {
		ast.Inspect(n, func(m ast.Node) bool {
			switch x := m.(type) {
			case *ast.BlockStmt:
				g := guarded
				for _, st := range x.List {
					walk(st, g)
					if earlyReturnWhenOff(st, alias) {
						g = true
					}
				}
				return false
			case *ast.IfStmt:
				if x.Init != nil {
					walk(x.Init, guarded)
				}
				walk(x.Cond, guarded)
				walk(x.Body, guarded || isDebugCall(x.Cond, alias, "Enabled"))
				if x.Else != nil {
					walk(x.Else, guarded)
				}
				return false
			case *ast.CallExpr:
				if !guarded && recordsWhileOff(x, alias, recorders) {
					for _, a := range x.Args {
						if allocates(a) {
							out = append(out, fmt.Sprintf("%s: an argument of a debug call is built even while VXC_DEBUG is off; guard it with %s.Enabled()", fset.Position(a.Pos()), alias))
						}
					}
				}
			}
			return true
		})
	}
	walk(f, false)
	return out
}

func earlyReturnWhenOff(st ast.Stmt, alias string) bool {
	is, ok := st.(*ast.IfStmt)
	if !ok || is.Init != nil || is.Else != nil || len(is.Body.List) != 1 {
		return false
	}
	not, ok := is.Cond.(*ast.UnaryExpr)
	if _, ret := is.Body.List[0].(*ast.ReturnStmt); !ret || !ok || not.Op != token.NOT {
		return false
	}
	return isDebugCall(not.X, alias, "Enabled")
}

func recordsWhileOff(c *ast.CallExpr, alias string, recorders map[string]bool) bool {
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	return (id.Name == alias && !slices.Contains(freeCalls, sel.Sel.Name)) || recorders[id.Name]
}

func isDebugCall(n ast.Node, alias string, names ...string) bool {
	c, ok := n.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == alias && slices.Contains(names, sel.Sel.Name)
}

func allocates(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.BasicLit, *ast.Ident, *ast.SelectorExpr:
		return false
	case *ast.ParenExpr:
		return allocates(x.X)
	case *ast.CompositeLit, *ast.FuncLit:
		return true
	case *ast.UnaryExpr:
		return allocates(x.X)
	case *ast.BinaryExpr:
		if x.Op == token.ADD && !isNumber(x.X) && !isNumber(x.Y) {
			return true
		}
		return allocates(x.X) || allocates(x.Y)
	case *ast.CallExpr:
		if id, ok := x.Fun.(*ast.Ident); ok && slices.Contains(freeFuncs, id.Name) && id.Name != "string" {
			return slices.ContainsFunc(x.Args, numericAllocates)
		}
		sel, ok := x.Fun.(*ast.SelectorExpr)
		return !ok || len(x.Args) != 0 || (sel.Sel.Name != "Len" && sel.Sel.Name != "Cap") || allocates(sel.X)
	case *ast.IndexExpr:
		return allocates(x.X) || allocates(x.Index)
	case *ast.StarExpr:
		return allocates(x.X)
	default:
		return true
	}
}

func numericAllocates(e ast.Expr) bool {
	if b, ok := e.(*ast.BinaryExpr); ok {
		return numericAllocates(b.X) || numericAllocates(b.Y)
	}
	return allocates(e)
}

func isNumber(e ast.Expr) bool {
	lit, ok := e.(*ast.BasicLit)
	return ok && (lit.Kind == token.INT || lit.Kind == token.FLOAT)
}

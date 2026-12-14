// Package copylocks is the copylocks pass of golang.org/x/tools/go/analysis/passes, owned by vxc: values containing a
// lock (sync.Mutex, sync.WaitGroup, any Lock/Unlock pair, sync.noCopy) copied, passed or received by value.
package copylocks

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/printer"
	"go/token"
	"go/types"
	"go/version"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports the same findings as the x/tools copylocks pass.
var Analyzer = &analysis.Analyzer{
	Name:             "copylocks",
	Doc:              "check for locks erroneously passed by value",
	URL:              "https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/copylock",
	Requires:         []*analysis.Analyzer{inspect.Analyzer},
	RunDespiteErrors: true,
	Run:              run,
}

var nodeFilter = []ast.Node{
	(*ast.AssignStmt)(nil),
	(*ast.CallExpr)(nil),
	(*ast.CompositeLit)(nil),
	(*ast.File)(nil),
	(*ast.FuncDecl)(nil),
	(*ast.FuncLit)(nil),
	(*ast.GenDecl)(nil),
	(*ast.RangeStmt)(nil),
	(*ast.ReturnStmt)(nil),
}

type checker struct {
	pass      *analysis.Pass
	goversion string
}

func run(pass *analysis.Pass) (any, error) {
	in := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	c := &checker{pass: pass}
	in.WithStack(nodeFilter, func(node ast.Node, push bool, stack []ast.Node) bool {
		if !push {
			return false
		}
		switch node := node.(type) {
		case *ast.File:
			c.goversion = fileVersion(pass.TypesInfo, node)
		case *ast.RangeStmt:
			c.rangeStmt(node)
		case *ast.FuncDecl:
			c.funcType(node.Name.Name, node.Recv, node.Type)
		case *ast.FuncLit:
			c.funcType("func", nil, node.Type)
		case *ast.CallExpr:
			c.callExpr(node)
		case *ast.AssignStmt:
			c.assign(node, parent(stack))
		case *ast.GenDecl:
			c.genDecl(node)
		case *ast.CompositeLit:
			c.compositeLit(node)
		case *ast.ReturnStmt:
			c.returnStmt(node)
		}
		return true
	})
	return nil, nil
}

func fileVersion(info *types.Info, file *ast.File) string {
	if v := info.FileVersions[file]; version.IsValid(v) {
		return v
	}
	return ""
}

func atLeast122(v string) bool {
	return v == "" || version.Compare(version.Lang(v), "go1.22") >= 0
}

func (c *checker) assign(assign *ast.AssignStmt, parent ast.Node) {
	pass := c.pass
	lhs := assign.Lhs
	for i, x := range assign.Rhs {
		if path := c.rhsPath(x); path != nil {
			pass.ReportRangef(x, "assignment copies lock value to %v: %v", format(pass, assign.Lhs[i]), path)
			lhs = nil
		}
	}

	if assign.Tok == token.DEFINE && atLeast122(c.goversion) {
		if parent, _ := parent.(*ast.ForStmt); parent != nil && parent.Init == assign {
			for _, l := range lhs {
				if id, ok := l.(*ast.Ident); ok && id.Name != "_" {
					if obj := pass.TypesInfo.Defs[id]; obj != nil && obj.Type() != nil {
						if path := c.lockPath(obj.Type()); path != nil {
							pass.ReportRangef(l, "for loop iteration copies lock value to %v: %v", format(pass, l), path)
						}
					}
				}
			}
		}
	}
}

func (c *checker) genDecl(gd *ast.GenDecl) {
	if gd.Tok != token.VAR {
		return
	}
	for _, spec := range gd.Specs {
		valueSpec := spec.(*ast.ValueSpec)
		for i, x := range valueSpec.Values {
			if path := c.rhsPath(x); path != nil {
				c.pass.ReportRangef(x, "variable declaration copies lock value to %v: %v", valueSpec.Names[i].Name, path)
			}
		}
	}
}

func (c *checker) compositeLit(cl *ast.CompositeLit) {
	for _, x := range cl.Elts {
		if node, ok := x.(*ast.KeyValueExpr); ok {
			x = node.Value
		}
		if path := c.rhsPath(x); path != nil {
			c.pass.ReportRangef(x, "literal copies lock value from %v: %v", format(c.pass, x), path)
		}
	}
}

func (c *checker) returnStmt(rs *ast.ReturnStmt) {
	for _, x := range rs.Results {
		if path := c.rhsPath(x); path != nil {
			c.pass.ReportRangef(x, "return copies lock value: %v", path)
		}
	}
}

func (c *checker) callExpr(ce *ast.CallExpr) {
	var id *ast.Ident
	switch fun := ce.Fun.(type) {
	case *ast.Ident:
		id = fun
	case *ast.SelectorExpr:
		id = fun.Sel
	}
	if fun, ok := c.pass.TypesInfo.Uses[id].(*types.Builtin); ok {
		switch fun.Name() {
		case "len", "cap", "Sizeof", "Offsetof", "Alignof":
			return
		}
	}
	for _, x := range ce.Args {
		if path := c.rhsPath(x); path != nil {
			c.pass.ReportRangef(x, "call of %s copies lock value: %v", format(c.pass, ce.Fun), path)
		}
	}
}

func (c *checker) funcType(name string, recv *ast.FieldList, typ *ast.FuncType) {
	pass := c.pass
	if recv != nil && len(recv.List) > 0 {
		expr := recv.List[0].Type
		if path := c.lockPath(pass.TypesInfo.Types[expr].Type); path != nil {
			pass.ReportRangef(expr, "%s passes lock by value: %v", name, path)
		}
	}
	if typ.Params != nil {
		for _, field := range typ.Params.List {
			expr := field.Type
			if path := c.lockPath(pass.TypesInfo.Types[expr].Type); path != nil {
				pass.ReportRangef(expr, "%s passes lock by value: %v", name, path)
			}
		}
	}
}

func (c *checker) rangeStmt(r *ast.RangeStmt) {
	c.rangeVar(r.Tok, r.Key)
	c.rangeVar(r.Tok, r.Value)
}

func (c *checker) rangeVar(rtok token.Token, e ast.Expr) {
	if e == nil {
		return
	}
	id, isID := e.(*ast.Ident)
	if isID && id.Name == "_" {
		return
	}
	var typ types.Type
	if rtok == token.DEFINE {
		if !isID {
			return
		}
		obj := c.pass.TypesInfo.Defs[id]
		if obj == nil {
			return
		}
		typ = obj.Type()
	} else {
		typ = c.pass.TypesInfo.Types[e].Type
	}
	if typ == nil {
		return
	}
	if path := c.lockPath(typ); path != nil {
		c.pass.Reportf(e.Pos(), "range var %s copies lock: %v", format(c.pass, e), path)
	}
}

type typePath []string

func (path typePath) String() string {
	n := len(path)
	var buf bytes.Buffer
	for i := range path {
		if i > 0 {
			fmt.Fprint(&buf, " contains ")
		}
		fmt.Fprint(&buf, path[n-i-1])
	}
	return buf.String()
}

func (c *checker) rhsPath(x ast.Expr) typePath {
	x = ast.Unparen(x)
	if _, ok := x.(*ast.CompositeLit); ok {
		return nil
	}
	if _, ok := x.(*ast.CallExpr); ok {
		return nil
	}
	if star, ok := x.(*ast.StarExpr); ok {
		if _, ok := ast.Unparen(star.X).(*ast.CallExpr); ok {
			return nil
		}
	}
	if tv, ok := c.pass.TypesInfo.Types[x]; ok && tv.IsValue() {
		return c.lockPath(tv.Type)
	}
	return nil
}

func (c *checker) lockPath(typ types.Type) typePath {
	if typ == nil {
		return nil
	}
	return c.walk(c.pass.Pkg, typ, map[types.Type]bool{})
}

func (c *checker) walk(tpkg *types.Package, typ types.Type, seen map[types.Type]bool) typePath {
	if typ == nil || seen[typ] {
		return nil
	}
	seen[typ] = true

	if tpar, ok := types.Unalias(typ).(*types.TypeParam); ok {
		for _, tm := range typeTerms(tpar) {
			if tm == nil {
				continue
			}
			subpath := c.walk(tpkg, tm.typ, seen)
			if len(subpath) > 0 {
				if tm.tilde {
					subpath[len(subpath)-1] = "~" + subpath[len(subpath)-1]
				}
				return append(subpath, typ.String())
			}
		}
		return nil
	}

	for {
		atyp, ok := typ.Underlying().(*types.Array)
		if !ok {
			break
		}
		typ = atyp.Elem()
	}

	if ttyp, ok := typ.Underlying().(*types.Tuple); ok {
		for v := range ttyp.Variables() {
			subpath := c.walk(tpkg, v.Type(), seen)
			if subpath != nil {
				return append(subpath, typ.String())
			}
		}
		return nil
	}

	styp, ok := typ.Underlying().(*types.Struct)
	if !ok {
		return nil
	}

	if types.Implements(types.NewPointer(typ), lockerType) && !types.Implements(typ, lockerType) {
		return typePath{typ.String()}
	}
	if isNoCopy(typ) {
		return typePath{typ.String()}
	}

	for i := range styp.NumFields() {
		subpath := c.walk(tpkg, styp.Field(i).Type(), seen)
		if subpath != nil {
			return append(subpath, typ.String())
		}
	}
	return nil
}

func isNoCopy(t types.Type) bool {
	named, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == "sync" && obj.Name() == "noCopy"
}

func typeTerms(tpar *types.TypeParam) []*term {
	constraint := tpar.Constraint()
	if constraint == nil {
		return nil
	}
	iface, ok := constraint.Underlying().(*types.Interface)
	if !ok {
		return nil
	}
	tset, err := computeTermSet(iface, map[types.Type]*termSet{}, 0)
	if err != nil || tset.terms.isAll() {
		return nil
	}
	return tset.terms
}

func format(pass *analysis.Pass, n ast.Node) string {
	var buf strings.Builder
	printer.Fprint(&buf, pass.Fset, n)
	return buf.String()
}

func parent(stack []ast.Node) ast.Node {
	if len(stack) >= 2 {
		return stack[len(stack)-2]
	}
	return nil
}

var lockerType = newLockerType()

func newLockerType() *types.Interface {
	nullary := types.NewSignatureType(nil, nil, nil, nil, nil, false)
	methods := []*types.Func{
		types.NewFunc(token.NoPos, nil, "Lock", nullary),
		types.NewFunc(token.NoPos, nil, "Unlock", nullary),
	}
	return types.NewInterfaceType(methods, nil).Complete()
}

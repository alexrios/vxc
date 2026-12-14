package gocritic

import (
	"bytes"
	"go/ast"
	"go/constant"
	"go/printer"
	"go/token"
	"go/types"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/go-critic/go-critic/linter"
	"github.com/go-toolsmith/astequal"
	"golang.org/x/tools/go/analysis"
)

const truncateLen = 100

type capture struct {
	name string
	node ast.Node
}

type rgReport struct {
	pos     token.Pos
	message string
	fix     *analysis.TextEdit
}

type rgRun struct {
	pass    *analysis.Pass
	file    *ast.File
	goVer   linter.GoVersion
	src     []byte
	loaded  bool
	reports []rgReport
}

func (r *rgRun) flush(warn func(Warning)) {
	if len(r.reports) > 1 {
		sort.Slice(r.reports, func(i, j int) bool { return r.reports[i].message < r.reports[j].message })
	}
	for _, x := range r.reports {
		warn(Warning{Pos: x.pos, Text: x.message, Fix: x.fix})
	}
}

func (r *rgRun) goAtLeast(major, minor int) bool {
	return r.goVer.Major == 0 || r.goVer.Major > major || (r.goVer.Major == major && r.goVer.Minor >= minor)
}

func (r *rgRun) fileBytes() []byte {
	if !r.loaded {
		r.loaded = true
		r.src, _ = os.ReadFile(r.pass.Fset.Position(r.file.Pos()).Filename)
	}
	return r.src
}

func (r *rgRun) text(n ast.Node) string {
	if a, ok := n.(arguments); ok && len(a) == 0 {
		return ""
	}
	from := r.pass.Fset.Position(n.Pos()).Offset
	to := r.pass.Fset.Position(n.End()).Offset
	src := r.fileBytes()
	if from >= 0 && from < len(src) && to >= 0 && to < len(src) {
		return string(src[from:to])
	}
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, r.pass.Fset, n); err != nil {
		panic(err)
	}
	return buf.String()
}

func truncateText(s string) string {
	const placeholder = "<...>"
	if len(s) <= truncateLen-len(placeholder) {
		return s
	}
	maxLen := truncateLen - len(placeholder)
	left := maxLen / 2
	right := maxLen%2 + left
	return s[:left] + placeholder + s[len(s)-right:]
}

func (r *rgRun) render(msg string, root ast.Node, caps []capture, truncate bool) string {
	if !strings.Contains(msg, "$") {
		return msg
	}
	sorted := append([]capture(nil), caps...)
	sort.Slice(sorted, func(i, j int) bool { return len(sorted[i].name) > len(sorted[j].name) })
	var out strings.Builder
	i := 0
	for {
		j := strings.IndexByte(msg[i:], '$')
		if j == -1 {
			out.WriteString(msg[i:])
			break
		}
		d := i + j
		out.WriteString(msg[i:d])
		var n ast.Node
		nameLen := 0
		if strings.HasPrefix(msg[d+1:], "$") {
			n, nameLen = root, 1
		} else {
			for _, c := range sorted {
				if strings.HasPrefix(msg[d+1:], c.name) {
					n, nameLen = c.node, len(c.name)
					break
				}
			}
		}
		if n != nil {
			t := r.text(n)
			if u, ok := n.(*ast.UnaryExpr); ok && u.Op == token.AND && strings.HasPrefix(msg[d+1+nameLen:], ".") {
				switch u.X.(type) {
				case *ast.Ident, *ast.IndexExpr, *ast.SelectorExpr:
					t = strings.TrimPrefix(t, "&")
				}
			}
			if truncate {
				t = truncateText(t)
			}
			out.WriteString(t)
		} else {
			out.WriteByte('$')
		}
		i = d + 1 + nameLen
	}
	return out.String()
}

func (r *rgRun) report(root ast.Node, at ast.Node, caps []capture, msg, suggest string) {
	if at == nil {
		at = root
	}
	x := rgReport{pos: at.Pos()}
	if msg == "" {
		msg = "suggestion: " + suggest
	}
	x.message = r.render(msg, root, caps, true)
	if suggest != "" {
		x.fix = &analysis.TextEdit{Pos: at.Pos(), End: at.End(), NewText: []byte(r.render(suggest, root, caps, false))}
	}
	r.reports = append(r.reports, x)
}

func (r *rgRun) typeOf(x ast.Expr) types.Type {
	if t := r.pass.TypesInfo.TypeOf(x); t != nil {
		return t
	}
	return types.Typ[types.Invalid]
}

func (r *rgRun) isConst(x ast.Expr) bool {
	tv, ok := r.pass.TypesInfo.Types[x]
	return ok && tv.Value != nil
}

func (r *rgRun) isConstSlice(x ast.Expr) bool {
	switch x := x.(type) {
	case *ast.CallExpr:
		if len(x.Args) != 1 {
			return false
		}
		lit, ok := x.Args[0].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return false
		}
		s, ok := r.pass.TypesInfo.TypeOf(x.Fun).(*types.Slice)
		if !ok {
			return false
		}
		b, ok := s.Elem().(*types.Basic)
		return ok && b.Kind() == types.Uint8
	case *ast.CompositeLit:
		for _, e := range x.Elts {
			if !r.isConst(e) {
				return false
			}
		}
		return true
	}
	return false
}

func (r *rgRun) isZeroInt(x ast.Expr) bool {
	tv := r.pass.TypesInfo.Types[x]
	return tv.Value != nil && tv.Value.Kind() == constant.Int && constant.Compare(tv.Value, token.EQL, constant.MakeInt64(0))
}

func (r *rgRun) isPure(x ast.Expr) bool {
	switch x := x.(type) {
	case *ast.StarExpr:
		return r.isPure(x.X)
	case *ast.BinaryExpr:
		return r.isPure(x.X) && r.isPure(x.Y)
	case *ast.UnaryExpr:
		return x.Op != token.ARROW && r.isPure(x.X)
	case *ast.BasicLit, *ast.Ident, *ast.FuncLit:
		return true
	case *ast.IndexExpr:
		return r.isPure(x.X) && r.isPure(x.Index)
	case *ast.SelectorExpr:
		return r.isPure(x.X)
	case *ast.ParenExpr:
		return r.isPure(x.X)
	case *ast.CompositeLit:
		for _, e := range x.Elts {
			if !r.isPure(e) {
				return false
			}
		}
		return true
	case *ast.CallExpr:
		if !r.isTypeExpr(x.Fun) {
			return false
		}
		for _, e := range x.Args {
			if !r.isPure(e) {
				return false
			}
		}
		return true
	}
	return false
}

func (r *rgRun) isTypeExpr(x ast.Expr) bool {
	switch x := x.(type) {
	case *ast.StarExpr:
		return r.isTypeExpr(x.X)
	case *ast.ParenExpr:
		return r.isTypeExpr(x.X)
	case *ast.SelectorExpr:
		return r.isTypeExpr(x.Sel)
	case *ast.Ident:
		_, ok := r.pass.TypesInfo.ObjectOf(x).(*types.TypeName)
		return ok
	case *ast.FuncType, *ast.StructType, *ast.InterfaceType, *ast.ArrayType, *ast.MapType, *ast.ChanType:
		return true
	}
	return false
}

func (r *rgRun) isString(x ast.Expr) bool {
	return types.Identical(r.typeOf(x), types.Typ[types.String])
}

func (r *rgRun) isSlice(x ast.Expr) bool {
	_, ok := r.typeOf(x).(*types.Slice)
	return ok
}

func (r *rgRun) isNamed(x ast.Expr, path, name string) bool {
	t, ok := r.typeOf(x).(*types.Named)
	if !ok || t.Obj().Pkg() == nil || t.Obj().Name() != name {
		return false
	}
	p := t.Obj().Pkg().Path()
	if i := strings.Index(p, "/vendor/"); i != -1 {
		p = p[i+len("/vendor/"):]
	}
	return p == path
}

var stdPackages = sync.OnceValue(func() map[string]string {
	return map[string]string{
		"fmt": "fmt", "io": "io", "sort": "sort", "os": "os", "httptest": "net/http/httptest",
		"bytes": "bytes", "draw": "image/draw", "filepath": "path/filepath", "flag": "flag", "http": "net/http",
		"image": "image", "math": "math", "reflect": "reflect", "regexp": "regexp", "strings": "strings",
		"sync": "sync", "types": "go/types", "unicode": "unicode",
	}
})

func (r *rgRun) pkgCall(x ast.Node, pkg, fn string, nargs int) (*ast.CallExpr, bool) {
	c, ok := x.(*ast.CallExpr)
	if !ok || c.Ellipsis.IsValid() || len(c.Args) != nargs {
		return nil, false
	}
	return c, r.isPkgSel(c.Fun, pkg, fn)
}

func (r *rgRun) isPkgSel(fun ast.Expr, pkg, fn string) bool {
	sel, ok := fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != fn {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	path, known := stdPackages()[pkg]
	if !known {
		return id.Name == pkg
	}
	if p, ok := r.pass.TypesInfo.ObjectOf(id).(*types.PkgName); ok {
		return p.Imported().Path() == path
	}
	return false
}

func isIdentNamed(x ast.Expr, name string) bool {
	id, ok := x.(*ast.Ident)
	return ok && id.Name == name
}

func isIntLit(x ast.Expr, v int64) bool {
	lit, ok := x.(*ast.BasicLit)
	if !ok || lit.Kind != token.INT {
		return false
	}
	n, err := strconv.ParseInt(lit.Value, 0, 64)
	return err == nil && n == v
}

func isNegOne(x ast.Expr) bool {
	u, ok := x.(*ast.UnaryExpr)
	return ok && u.Op == token.SUB && isIntLit(u.X, 1)
}

func eq(a, b ast.Node) bool { return astequal.Node(a, b) }

func isTextSel(x ast.Expr, pkg, fn string) bool {
	sel, ok := x.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == fn && isIdentNamed(sel.X, pkg)
}

func selectorOf(x ast.Expr, name string) (*ast.SelectorExpr, bool) {
	s, ok := x.(*ast.SelectorExpr)
	return s, ok && s.Sel.Name == name
}

func singleAssign(s ast.Stmt, tok token.Token) (lhs, rhs ast.Expr, ok bool) {
	a, isA := s.(*ast.AssignStmt)
	if !isA || a.Tok != tok || len(a.Lhs) != 1 || len(a.Rhs) != 1 {
		return nil, nil, false
	}
	return a.Lhs[0], a.Rhs[0], true
}

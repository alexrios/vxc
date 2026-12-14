package gocritic

import (
	"go/ast"
	"go/token"
	"go/types"
	"go/version"
	"strings"

	"github.com/go-critic/go-critic/linter"
	"github.com/go-toolsmith/astfmt"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ast/inspector"
)

type context struct {
	params    linter.CheckerParams
	file      inspector.Cursor
	info      *types.Info
	sizes     types.Sizes
	fset      *token.FileSet
	printer   *astfmt.Printer
	goVersion linter.GoVersion
	warn      func(Warning)
}

func newContext(pass *analysis.Pass, target string) *context {
	c := &context{info: pass.TypesInfo, sizes: pass.TypesSizes, fset: pass.Fset, printer: astfmt.NewPrinter(pass.Fset)}
	if target == "" {
		target = version.Lang(pass.Pkg.GoVersion())
	}
	if v, err := linter.ParseGoVersion(target); err == nil {
		c.goVersion = v
	}
	return c
}

func (c *context) report(node ast.Node, format string, args ...any) {
	c.warn(Warning{Pos: node.Pos(), Text: c.printer.Sprintf(format, args...)})
}

func (c *context) reportFix(node ast.Node, replacement string, format string, args ...any) {
	c.warn(Warning{
		Pos:  node.Pos(),
		Text: c.printer.Sprintf(format, args...),
		Fix:  &analysis.TextEdit{Pos: node.Pos(), End: node.End(), NewText: []byte(replacement)},
	})
}

func (c *context) typeOf(x ast.Expr) types.Type {
	if t := c.info.TypeOf(x); t != nil {
		return t
	}
	return types.Typ[types.Invalid]
}

type checker func(*context) walker

type walker interface {
	walkFile(*ast.File)
}

func (c *context) sizeOf(typ types.Type) (size int64, ok bool) {
	if _, isParam := typ.(*types.TypeParam); isParam {
		return 0, false
	}
	if named, isNamed := typ.(*types.Named); isNamed && named.TypeParams() != nil {
		return 0, false
	}
	defer func() {
		if r := recover(); r != nil {
			if msg, isString := r.(string); isString && strings.Contains(msg, "assertion failed") {
				size, ok = 0, false
				return
			}
			panic(r)
		}
	}()
	return c.sizes.Sizeof(typ), true
}

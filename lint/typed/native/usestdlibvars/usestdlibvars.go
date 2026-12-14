// Package usestdlibvars is the usestdlibvars analyzer of github.com/sashamelentyev/usestdlibvars v1.29.0, owned by vxc:
// it reports literals that the Go standard library names as constants, with golangci-lint's usestdlibvars settings.
package usestdlibvars

import (
	"fmt"
	"go/ast"
	"go/token"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/usestdlibvars/internal/mapping"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

type options struct {
	httpMethod, httpStatusCode, timeDateMonth, timeWeekday, timeMonth, timeLayout   bool
	cryptoHash, rpcDefaultPath, sqlIsolationLevel, tlsSignatureScheme, constantKind bool
}

// Analyzer is usestdlibvars with golangci-lint's default settings.
var Analyzer = New(typedapi.UsestdlibvarsSettings{})

// New returns the analyzer with the settings of golangci-lint's usestdlibvars; nil http settings keep true.
func New(s typedapi.UsestdlibvarsSettings) *analysis.Analyzer {
	o := options{
		httpMethod:         orTrue(s.HTTPMethod),
		httpStatusCode:     orTrue(s.HTTPStatusCode),
		timeDateMonth:      s.TimeDateMonth,
		timeWeekday:        s.TimeWeekday,
		timeMonth:          s.TimeMonth,
		timeLayout:         s.TimeLayout,
		cryptoHash:         s.CryptoHash,
		rpcDefaultPath:     s.DefaultRPCPath,
		sqlIsolationLevel:  s.SQLIsolationLevel,
		tlsSignatureScheme: s.TLSSignatureScheme,
		constantKind:       s.ConstantKind,
	}
	return &analysis.Analyzer{
		Name: "usestdlibvars",
		Doc:  "A linter that detect the possibility to use variables/constants from the Go standard library.",
		Run: func(pass *analysis.Pass) (any, error) {
			for _, f := range pass.Files {
				ast.Inspect(f, func(n ast.Node) bool {
					o.visit(pass, n)
					return true
				})
			}
			return nil, nil
		},
	}
}

// Configure builds the analyzer from the linters.settings.usestdlibvars entries of the configuration.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.UsestdlibvarsSettings]("usestdlibvars", m)
	if err != nil {
		return nil, fmt.Errorf("usestdlibvars settings: %w", err)
	}
	return New(s), nil
}

func orTrue(b *bool) bool {
	return b == nil || *b
}

func (o options) visit(pass *analysis.Pass, node ast.Node) {
	switch n := node.(type) {
	case *ast.CallExpr:
		fun, ok := n.Fun.(*ast.SelectorExpr)
		if !ok {
			return
		}
		x, ok := fun.X.(*ast.Ident)
		if !ok {
			return
		}
		o.funArgs(pass, x, fun, n.Args)
	case *ast.BasicLit:
		for _, c := range []struct {
			on    bool
			table func() map[string]string
		}{
			{o.timeWeekday, mapping.TimeWeekday},
			{o.timeMonth, mapping.TimeMonth},
			{o.timeLayout, mapping.TimeLayout},
			{o.cryptoHash, mapping.CryptoHash},
			{o.rpcDefaultPath, mapping.RPCDefaultPath},
			{o.sqlIsolationLevel, mapping.SQLIsolationLevel},
			{o.tlsSignatureScheme, mapping.TLSSignatureScheme},
			{o.constantKind, mapping.ConstantKind},
		} {
			if c.on {
				check(pass, n, c.table())
			}
		}
	case *ast.CompositeLit:
		typ, ok := n.Type.(*ast.SelectorExpr)
		if !ok {
			return
		}
		x, ok := typ.X.(*ast.Ident)
		if !ok {
			return
		}
		o.typeElts(pass, x, typ, n.Elts)
	case *ast.BinaryExpr:
		switch n.Op {
		case token.LSS, token.GTR, token.LEQ, token.GEQ, token.QUO, token.ADD, token.SUB, token.MUL:
			return
		}
		x, ok := n.X.(*ast.SelectorExpr)
		if !ok {
			return
		}
		y, ok := n.Y.(*ast.BasicLit)
		if !ok {
			return
		}
		o.binaryExpr(pass, x, y)
	case *ast.SwitchStmt:
		if x, ok := n.Tag.(*ast.SelectorExpr); ok {
			o.switchStmt(pass, x, n.Body.List)
		}
	}
}

func (o options) funArgs(pass *analysis.Pass, x *ast.Ident, fun *ast.SelectorExpr, args []ast.Expr) {
	switch x.Name {
	case "http":
		switch fun.Sel.Name {
		case "NewRequest":
			if o.httpMethod {
				methodArg(pass, args, 3, 0)
			}
		case "NewRequestWithContext":
			if o.httpMethod {
				methodArg(pass, args, 4, 1)
			}
		case "Error":
			if o.httpStatusCode {
				statusArg(pass, args, 3, 2)
			}
		case "StatusText":
			if o.httpStatusCode {
				statusArg(pass, args, 1, 0)
			}
		case "Redirect":
			if o.httpStatusCode {
				statusArg(pass, args, 4, 3)
			}
		case "RedirectHandler":
			if o.httpStatusCode {
				statusArg(pass, args, 2, 1)
			}
		}
	case "httptest":
		if fun.Sel.Name == "NewRequest" && o.httpMethod {
			methodArg(pass, args, 3, 0)
		}
	case "syslog":
	case "time":
		if fun.Sel.Name == "Date" && o.timeDateMonth {
			if lit := litArg(args, 8, 1, token.INT); lit != nil {
				check(pass, lit, mapping.TimeDateMonth())
			}
		}
	default:
		if fun.Sel.Name == "WriteHeader" && o.httpStatusCode {
			statusArg(pass, args, 1, 0)
		}
	}
}

func methodArg(pass *analysis.Pass, args []ast.Expr, count, idx int) {
	if lit := litArg(args, count, idx, token.STRING); lit != nil {
		checkMethod(pass, lit)
	}
}

func statusArg(pass *analysis.Pass, args []ast.Expr, count, idx int) {
	if lit := litArg(args, count, idx, token.INT); lit != nil {
		check(pass, lit, mapping.HTTPStatusCode())
	}
}

func (o options) typeElts(pass *analysis.Pass, x *ast.Ident, typ *ast.SelectorExpr, elts []ast.Expr) {
	switch x.Name {
	case "http":
		switch typ.Sel.Name {
		case "Request":
			if o.httpMethod {
				if lit := eltLit(elts, "Method"); lit != nil {
					checkMethod(pass, lit)
				}
			}
		case "Response":
			if o.httpStatusCode {
				if lit := eltLit(elts, "StatusCode"); lit != nil {
					check(pass, lit, mapping.HTTPStatusCode())
				}
			}
		}
	case "httptest":
		if typ.Sel.Name == "ResponseRecorder" && o.httpStatusCode {
			if lit := eltLit(elts, "Code"); lit != nil {
				check(pass, lit, mapping.HTTPStatusCode())
			}
		}
	}
}

func (o options) binaryExpr(pass *analysis.Pass, x *ast.SelectorExpr, y *ast.BasicLit) {
	switch x.Sel.Name {
	case "StatusCode":
		if o.httpStatusCode {
			check(pass, y, mapping.HTTPStatusCode())
		}
	case "Method":
		if o.httpMethod {
			checkMethod(pass, y)
		}
	}
}

func (o options) switchStmt(pass *analysis.Pass, x *ast.SelectorExpr, cases []ast.Stmt) {
	var test func(*analysis.Pass, *ast.BasicLit)
	switch x.Sel.Name {
	case "StatusCode":
		if !o.httpStatusCode {
			return
		}
		test = func(p *analysis.Pass, l *ast.BasicLit) { check(p, l, mapping.HTTPStatusCode()) }
	case "Method":
		if !o.httpMethod {
			return
		}
		test = checkMethod
	default:
		return
	}
	for _, c := range cases {
		cc, ok := c.(*ast.CaseClause)
		if !ok {
			continue
		}
		for _, expr := range cc.List {
			if lit, ok := expr.(*ast.BasicLit); ok {
				test(pass, lit)
			}
		}
	}
}

func checkMethod(pass *analysis.Pass, lit *ast.BasicLit) {
	cur := value(lit)
	if repl, ok := mapping.HTTPMethod()[strings.ToUpper(cur)]; ok {
		report(pass, lit, cur, repl)
	}
}

func check(pass *analysis.Pass, lit *ast.BasicLit, table map[string]string) {
	cur := value(lit)
	if repl, ok := table[cur]; ok {
		report(pass, lit, cur, repl)
	}
}

func litArg(args []ast.Expr, count, idx int, kind token.Token) *ast.BasicLit {
	if len(args) != count || idx > count-1 {
		return nil
	}
	lit, ok := args[idx].(*ast.BasicLit)
	if !ok || lit.Kind != kind {
		return nil
	}
	return lit
}

func eltLit(elts []ast.Expr, key string) *ast.BasicLit {
	for _, e := range elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		ident, ok := kv.Key.(*ast.Ident)
		if !ok || ident.Name != key {
			continue
		}
		if lit, ok := kv.Value.(*ast.BasicLit); ok {
			return lit
		}
	}
	return nil
}

func value(lit *ast.BasicLit) string {
	return strings.ReplaceAll(lit.Value, "\"", "")
}

func report(pass *analysis.Pass, lit *ast.BasicLit, cur, repl string) {
	pass.Report(analysis.Diagnostic{
		Pos:     lit.Pos(),
		Message: fmt.Sprintf("%q can be replaced by %s", cur, repl),
		SuggestedFixes: []analysis.SuggestedFix{{
			TextEdits: []analysis.TextEdit{{
				Pos:     lit.Pos(),
				End:     lit.End(),
				NewText: []byte(repl),
			}},
		}},
	})
}

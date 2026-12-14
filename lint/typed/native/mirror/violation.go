package mirror

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/printer"
	"go/token"
	"path"

	"golang.org/x/tools/go/analysis"
)

type violationKind int

const (
	kindFunction violationKind = iota + 1
	kindMethod
)

const (
	typeStrings     = "string"
	typeBytes       = "[]byte"
	typeByte        = "byte"
	typeRune        = "rune"
	typeUntypedRune = "untyped rune"
)

type violation struct {
	kind       violationKind
	args       []int
	argsType   string
	targets    string
	pkg        string
	altPkg     string
	structName string
	caller     string
	altCaller  string

	base      []byte
	callExpr  *ast.CallExpr
	arguments map[int]ast.Expr
}

func (v *violation) with(base []byte, e *ast.CallExpr, args map[int]ast.Expr) *violation {
	v.base = base
	v.callExpr = e
	v.arguments = args
	return v
}

func (v *violation) argType() string {
	if v.argsType != "" {
		return v.argsType
	}

	if v.targets == typeStrings {
		return typeBytes
	}

	return typeStrings
}

func (v *violation) message() string {
	if v.kind == kindMethod {
		return fmt.Sprintf("avoid allocations with (*%s.%s).%s", path.Base(v.pkg), v.structName, v.altCaller)
	}

	pkg := v.pkg
	if len(v.altPkg) > 0 {
		pkg = v.altPkg
	}

	return fmt.Sprintf("avoid allocations with %s.%s", path.Base(pkg), v.altCaller)
}

func (v *violation) suggest(fset *token.FileSet) []byte {
	var buf bytes.Buffer

	if len(v.base) > 0 {
		buf.Write(v.base)
		buf.WriteString(".")
	}

	buf.WriteString(v.altCaller)
	buf.WriteByte('(')
	for idx := range v.callExpr.Args {
		if arg, ok := v.arguments[idx]; ok {
			_ = printer.Fprint(&buf, fset, arg)
		} else {
			_ = printer.Fprint(&buf, fset, v.callExpr.Args[idx])
		}

		if idx != len(v.callExpr.Args)-1 {
			buf.WriteString(", ")
		}
	}
	buf.WriteByte(')')

	return buf.Bytes()
}

func (v *violation) diagnostic(fset *token.FileSet) analysis.Diagnostic {
	diagnostic := analysis.Diagnostic{
		Pos:     v.callExpr.Pos(),
		End:     v.callExpr.Pos(),
		Message: v.message(),
	}

	var buf bytes.Buffer
	_ = printer.Fprint(&buf, fset, v.callExpr)
	singleLine := bytes.IndexByte(buf.Bytes(), '\n') < 0

	altPkg := v.altPkg
	if altPkg == "" {
		altPkg = v.pkg
	}

	if singleLine && (v.kind == kindMethod || (v.kind == kindFunction && altPkg == v.pkg)) {
		diagnostic.SuggestedFixes = []analysis.SuggestedFix{{
			Message: "Fix Issue With",
			TextEdits: []analysis.TextEdit{{
				Pos: v.callExpr.Pos(), End: v.callExpr.End(), NewText: v.suggest(fset),
			}},
		}}
	}

	return diagnostic
}

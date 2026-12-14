package checkers

import (
	"bytes"
	"go/ast"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/testifylint/analysisutil"
)

func formatAsCallArgs(pass *analysis.Pass, args ...ast.Expr) []byte {
	if len(args) == 0 {
		return []byte("")
	}

	var buf bytes.Buffer
	for i, arg := range args {
		buf.Write(analysisutil.NodeBytes(pass.Fset, arg))
		if i != len(args)-1 {
			buf.WriteString(", ")
		}
	}
	return buf.Bytes()
}

func formatWithStringCastForBytes(pass *analysis.Pass, e ast.Expr) []byte {
	if !hasBytesType(pass, e) {
		return analysisutil.NodeBytes(pass.Fset, e)
	}

	if se, ok := isBufferBytesCall(pass, e); ok {
		return []byte(analysisutil.NodeString(pass.Fset, se) + ".String()")
	}
	return []byte("string(" + analysisutil.NodeString(pass.Fset, e) + ")")
}

func isBufferBytesCall(pass *analysis.Pass, e ast.Expr) (ast.Node, bool) {
	ce, ok := e.(*ast.CallExpr)
	if !ok {
		return nil, false
	}

	se, ok := ce.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil, false
	}

	if !isIdentWithName("Bytes", se.Sel) {
		return nil, false
	}
	if t := pass.TypesInfo.TypeOf(se.X); t != nil {

		return se.X, strings.TrimPrefix(t.String(), "*") == "bytes.Buffer"
	}

	return nil, false
}

// Package asciicheck is the asciicheck analyzer of github.com/golangci/asciicheck v0.5.0: identifiers that hold a
// non-ASCII character are reported, with the first such character.
package asciicheck

import (
	"fmt"
	"go/ast"
	"go/token"
	"unicode"
	"unicode/utf8"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports the identifiers of a package whose name holds a character outside ASCII.
var Analyzer = &analysis.Analyzer{
	Name:     "asciicheck",
	Doc:      "checks that all code identifiers does not have non-ASCII symbols in the name",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

var nodeFilter = []ast.Node{
	(*ast.File)(nil),
	(*ast.ImportSpec)(nil),
	(*ast.TypeSpec)(nil),
	(*ast.ValueSpec)(nil),
	(*ast.FuncDecl)(nil),
	(*ast.StructType)(nil),
	(*ast.FuncType)(nil),
	(*ast.InterfaceType)(nil),
	(*ast.LabeledStmt)(nil),
	(*ast.AssignStmt)(nil),
}

func run(pass *analysis.Pass) (any, error) {
	pass.ResultOf[inspect.Analyzer].(*inspector.Inspector).Preorder(nodeFilter, func(n ast.Node) {
		switch n := n.(type) {
		case *ast.File:
			check(pass, n.Name)
		case *ast.ImportSpec:
			check(pass, n.Name)
		case *ast.TypeSpec:
			check(pass, n.Name)
			fields(pass, n.TypeParams)
		case *ast.ValueSpec:
			for _, name := range n.Names {
				check(pass, name)
			}
		case *ast.FuncDecl:
			check(pass, n.Name)
			fields(pass, n.Recv)
		case *ast.StructType:
			fields(pass, n.Fields)
		case *ast.FuncType:
			fields(pass, n.TypeParams)
			fields(pass, n.Params)
			fields(pass, n.Results)
		case *ast.InterfaceType:
			fields(pass, n.Methods)
		case *ast.LabeledStmt:
			check(pass, n.Label)
		case *ast.AssignStmt:
			if n.Tok != token.DEFINE {
				return
			}
			for _, expr := range n.Lhs {
				if ident, ok := expr.(*ast.Ident); ok {
					check(pass, ident)
				}
			}
		}
	})
	return nil, nil
}

func check(pass *analysis.Pass, v *ast.Ident) {
	if v == nil {
		return
	}
	if ch, ok := ascii(v.Name); !ok {
		pass.Report(analysis.Diagnostic{
			Pos:     v.Pos(),
			Message: fmt.Sprintf("identifier %q contain non-ASCII character: %#U", v.Name, ch),
		})
	}
}

func fields(pass *analysis.Pass, f *ast.FieldList) {
	if f == nil {
		return
	}
	for _, f := range f.List {
		for _, name := range f.Names {
			check(pass, name)
		}
	}
}

func ascii(s string) (rune, bool) {
	if len(s) == 1 {
		r, size := utf8.DecodeRuneInString(s)
		return r, size < 2
	}
	for _, r := range s {
		if r > unicode.MaxASCII {
			return r, false
		}
	}
	return 0, true
}

// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/httpresponse/httpresponse.go; DO NOT EDIT.

// Copyright 2016 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package httpresponse

import (
	"go/ast"
	"go/types"
	"slices"

	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/typesinternal"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

const Doc = `check for mistakes using HTTP responses

A common mistake when using the net/http package is to defer a function
call to close the http.Response Body before checking the error that
determines whether the response is valid:

	resp, err := http.Head(url)
	defer resp.Body.Close()
	if err != nil {
		log.Fatal(err)
	}
	// (defer statement belongs here)

This checker helps uncover latent nil dereference bugs by reporting a
diagnostic for such mistakes.`

var Analyzer = &analysis.Analyzer{
	Name:     "httpresponse",
	Doc:      Doc,
	URL:      "https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/httpresponse",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

func run(pass *analysis.Pass) (any, error) {
	inspect := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)

	if !typesinternal.Imports(pass.Pkg, "net/http") {
		return nil, nil
	}

	nodeFilter := []ast.Node{
		(*ast.CallExpr)(nil),
	}
	inspect.WithStack(nodeFilter, func(n ast.Node, push bool, stack []ast.Node) bool {
		if !push {
			return true
		}
		call := n.(*ast.CallExpr)
		if !isHTTPFuncOrMethodOnClient(pass.TypesInfo, call) {
			return true
		}

		stmts, ncalls := restOfBlock(stack)
		if len(stmts) < 2 {

			return true
		}

		if ncalls > 1 {
			return true
		}

		asg, ok := stmts[0].(*ast.AssignStmt)
		if !ok {
			return true
		}

		resp := rootIdent(asg.Lhs[0])
		if resp == nil {
			return true
		}

		def, ok := stmts[1].(*ast.DeferStmt)
		if !ok {
			return true
		}
		root := rootIdent(def.Call.Fun)
		if root == nil {
			return true
		}

		if resp.Obj == root.Obj {
			pass.ReportRangef(root, "using %s before checking for errors", resp.Name)
		}
		return true
	})
	return nil, nil
}

func isHTTPFuncOrMethodOnClient(info *types.Info, expr *ast.CallExpr) bool {
	fun, _ := expr.Fun.(*ast.SelectorExpr)
	sig, ok := info.Types[fun].Type.(*types.Signature)
	if !ok {
		return false
	}

	res := sig.Results()
	if res.Len() != 2 {
		return false
	}
	if !typesinternal.IsPointerToNamed(res.At(0).Type(), "net/http", "Response") {
		return false
	}

	errorType := types.Universe.Lookup("error").Type()
	if !types.Identical(res.At(1).Type(), errorType) {
		return false
	}

	typ := info.Types[fun.X].Type
	if typ == nil {
		id, ok := fun.X.(*ast.Ident)
		return ok && id.Name == "http"
	}

	if typesinternal.IsTypeNamed(typ, "net/http", "Client") {
		return true
	}
	ptr, ok := types.Unalias(typ).(*types.Pointer)
	return ok && typesinternal.IsTypeNamed(ptr.Elem(), "net/http", "Client")
}

func restOfBlock(stack []ast.Node) ([]ast.Stmt, int) {
	var ncalls int
	for i, n := range slices.Backward(stack) {
		if b, ok := n.(*ast.BlockStmt); ok {
			for j, v := range b.List {
				if v == stack[i+1] {
					return b.List[j:], ncalls
				}
			}
			break
		}

		if _, ok := n.(*ast.CallExpr); ok {
			ncalls++
		}
	}
	return nil, 0
}

func rootIdent(n ast.Node) *ast.Ident {
	switch n := n.(type) {
	case *ast.SelectorExpr:
		return rootIdent(n.X)
	case *ast.Ident:
		return n
	default:
		return nil
	}
}

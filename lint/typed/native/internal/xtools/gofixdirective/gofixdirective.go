// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/internal/gofixdirective/gofixdirective.go; DO NOT EDIT.

// Copyright 2025 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gofixdirective

import (
	"go/ast"
	"go/token"
	"go/types"

	internalastutil "github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/astutil"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ast/inspector"
)

type Handler interface {
	HandleFunc(*ast.FuncDecl)
	HandleAlias(*ast.TypeSpec)
	HandleConst(name, rhs *ast.Ident)
}

func Find(pass *analysis.Pass, root inspector.Cursor, h Handler) {
	for cur := range root.Preorder((*ast.FuncDecl)(nil), (*ast.GenDecl)(nil)) {
		switch decl := cur.Node().(type) {
		case *ast.FuncDecl:
			findFunc(decl, h)

		case *ast.GenDecl:
			if decl.Tok != token.CONST && decl.Tok != token.TYPE {
				continue
			}
			declInline := hasFixInline(decl.Doc)

			for _, spec := range decl.Specs {
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					findAlias(pass, spec, declInline, h)

				case *ast.ValueSpec:
					findConst(pass, spec, declInline, h)
				}
			}
		}
	}
}

func findFunc(decl *ast.FuncDecl, h Handler) {
	if !hasFixInline(decl.Doc) {
		return
	}
	if h != nil {
		h.HandleFunc(decl)
	}
}

func findAlias(pass *analysis.Pass, spec *ast.TypeSpec, declInline bool, h Handler) {
	if !declInline && !hasFixInline(spec.Doc) {
		return
	}
	if !spec.Assign.IsValid() {
		pass.Reportf(spec.Pos(), "invalid //go:fix inline directive: not a type alias")
		return
	}

	for n := range ast.Preorder(spec.Type) {
		if ar, ok := n.(*ast.ArrayType); ok && ar.Len != nil {

			if lit, ok := ast.Unparen(ar.Len).(*ast.BasicLit); ok && lit.Kind == token.INT {
				continue
			}
			pass.Reportf(spec.Pos(), "invalid //go:fix inline directive: array types not supported")
			return
		}
	}
	if h != nil {
		h.HandleAlias(spec)
	}
}

func findConst(pass *analysis.Pass, spec *ast.ValueSpec, declInline bool, h Handler) {
	specInline := hasFixInline(spec.Doc)
	if declInline || specInline {
		for i, nameIdent := range spec.Names {
			if i >= len(spec.Values) {

				break
			}
			var rhsIdent *ast.Ident
			switch val := spec.Values[i].(type) {
			case *ast.Ident:

				if pass.TypesInfo.Uses[val] == builtinIota {
					pass.Reportf(val.Pos(), "invalid //go:fix inline directive: const value is iota")
					return
				}
				rhsIdent = val
			case *ast.SelectorExpr:
				rhsIdent = val.Sel
			default:
				pass.Reportf(val.Pos(), "invalid //go:fix inline directive: const value is not the name of another constant")
				return
			}
			if h != nil {
				h.HandleConst(nameIdent, rhsIdent)
			}
		}
	}
}

func hasFixInline(cg *ast.CommentGroup) bool {
	for _, d := range internalastutil.Directives(cg) {
		if d.Tool == "go" && d.Name == "fix" && d.Args == "inline" {
			return true
		}
	}
	return false
}

var builtinIota = types.Universe.Lookup("iota")

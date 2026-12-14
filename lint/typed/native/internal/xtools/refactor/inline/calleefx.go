// Code generated from golang.org/x/tools@v0.52.0/internal/refactor/inline/calleefx.go; DO NOT EDIT.

// Copyright 2023 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package inline

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/typesinternal"
)

const (
	rinf = -1
	winf = -2
)

func calleefx(info *types.Info, body *ast.BlockStmt, paramInfos map[*types.Var]*paramInfo) []int {

	var effects []int
	seen := make(map[int]bool)
	effect := func(i int) {
		if !seen[i] {
			seen[i] = true
			effects = append(effects, i)
		}
	}

	unknown := func() {
		effect(winf)

		sortedParams := make([]*types.Var, 0, len(paramInfos))
		for obj, pinfo := range paramInfos {
			if !pinfo.IsResult && len(pinfo.Refs) > 0 {
				sortedParams = append(sortedParams, obj)
			}
		}
		slices.SortFunc(sortedParams, func(a, b *types.Var) int {
			return paramInfos[a].Index - paramInfos[b].Index
		})
		for _, obj := range sortedParams {
			effect(paramInfos[obj].Index)
		}
	}

	var visitExpr func(n ast.Expr)
	var visitStmt func(n ast.Stmt) bool
	visitExpr = func(n ast.Expr) {
		switch n := n.(type) {
		case *ast.Ident:
			if v, ok := info.Uses[n].(*types.Var); ok && !v.IsField() {

				if v.Parent() == v.Pkg().Scope() {
					effect(rinf)
				}

				if pinfo, ok := paramInfos[v]; ok && !pinfo.IsResult {
					effect(pinfo.Index)
				}

			}

		case *ast.BasicLit:

		case *ast.FuncLit:

		case *ast.CompositeLit:
			for _, elt := range n.Elts {
				visitExpr(elt)
			}

		case *ast.ParenExpr:
			visitExpr(n.X)

		case *ast.SelectorExpr:
			if seln, ok := info.Selections[n]; ok {
				visitExpr(n.X)

				switch seln.Kind() {
				case types.MethodExpr:

				case types.MethodVal, types.FieldVal:

					if indirectSelection(seln) {
						effect(rinf)
					}
				}
			} else {

				visitExpr(n.Sel)
			}

		case *ast.IndexExpr:
			if tv := info.Types[n.Index]; tv.IsType() {

			} else {
				visitExpr(n.X)
				visitExpr(n.Index)
				switch tv.Type.Underlying().(type) {
				case *types.Slice, *types.Pointer:
					effect(rinf)
				}
			}

		case *ast.IndexListExpr:

		case *ast.SliceExpr:
			visitExpr(n.X)
			visitExpr(n.Low)
			visitExpr(n.High)
			visitExpr(n.Max)

		case *ast.TypeAssertExpr:
			visitExpr(n.X)

		case *ast.CallExpr:
			if info.Types[n.Fun].IsType() {

				visitExpr(n.Args[0])
			} else {

				visitExpr(n.Fun)
				for i, arg := range n.Args {
					if i == 0 && info.Types[arg].IsType() {
						continue
					}
					visitExpr(arg)
				}

				if !typesinternal.CallsPureBuiltin(info, n) {
					unknown()
				}
			}

		case *ast.StarExpr:
			visitExpr(n.X)
			effect(rinf)

		case *ast.UnaryExpr:
			visitExpr(n.X)
			if n.Op == token.ARROW {
				unknown()
			}

		case *ast.BinaryExpr:
			visitExpr(n.X)
			visitExpr(n.Y)

		case *ast.KeyValueExpr:
			visitExpr(n.Key)
			visitExpr(n.Value)

		case *ast.BadExpr:

		case nil:

		default:

			panic(n)
		}
	}

	visitStmt = func(n ast.Stmt) bool {
		switch n := n.(type) {
		case *ast.DeclStmt:
			decl := n.Decl.(*ast.GenDecl)
			for _, spec := range decl.Specs {
				switch spec := spec.(type) {
				case *ast.ValueSpec:
					for _, v := range spec.Values {
						visitExpr(v)
					}

				case *ast.TypeSpec:

				}
			}

		case *ast.LabeledStmt:
			return visitStmt(n.Stmt)

		case *ast.ExprStmt:
			visitExpr(n.X)

		case *ast.SendStmt:
			visitExpr(n.Chan)
			visitExpr(n.Value)
			unknown()

		case *ast.IncDecStmt:
			visitExpr(n.X)
			unknown()

		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				visitExpr(lhs)
			}
			for _, rhs := range n.Rhs {
				visitExpr(rhs)
			}
			for _, lhs := range n.Lhs {
				id, _ := lhs.(*ast.Ident)
				if id != nil && id.Name == "_" {
					continue
				}
				if n.Tok == token.DEFINE && id != nil && info.Defs[id] != nil {
					continue
				}
				unknown()
				break
			}

		case *ast.GoStmt:
			visitExpr(n.Call.Fun)
			for _, arg := range n.Call.Args {
				visitExpr(arg)
			}
			unknown()

		case *ast.DeferStmt:
			visitExpr(n.Call.Fun)
			for _, arg := range n.Call.Args {
				visitExpr(arg)
			}
			unknown()

		case *ast.ReturnStmt:
			for _, res := range n.Results {
				visitExpr(res)
			}
			return false

		case *ast.BlockStmt:
			for _, stmt := range n.List {
				if !visitStmt(stmt) {
					return false
				}
			}

		case *ast.BranchStmt:
			unknown()

		case *ast.IfStmt:
			visitStmt(n.Init)
			visitExpr(n.Cond)
			unknown()

		case *ast.SwitchStmt:
			visitStmt(n.Init)
			visitExpr(n.Tag)
			unknown()

		case *ast.TypeSwitchStmt:
			visitStmt(n.Init)
			visitStmt(n.Assign)
			unknown()

		case *ast.SelectStmt:
			unknown()

		case *ast.ForStmt:
			visitStmt(n.Init)
			visitExpr(n.Cond)
			unknown()

		case *ast.RangeStmt:
			visitExpr(n.X)
			unknown()

		case *ast.EmptyStmt, *ast.BadStmt:

		case nil:

		default:
			panic(n)
		}
		return true
	}
	visitStmt(body)

	return effects
}

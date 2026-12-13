// adapted from golang.org/x/tools@v0.52.0/go/analysis/passes/modernize/maps.go

// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package modernize

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"

	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/versions"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/astutil"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/refactor"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/typeparams"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/typesinternal"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// MapsLoopAnalyzer is the mapsloop sub-analyzer of the modernize suite.
var MapsLoopAnalyzer = &analysis.Analyzer{
	Name:     "mapsloop",
	Doc:      docOf("mapsloop"),
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      mapsloop,
	URL:      "https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/modernize#hdr-Analyzer_mapsloop",
}

func mapsloop(pass *analysis.Pass) (any, error) {

	if within(pass, "maps", "bytes", "runtime") {
		return nil, nil
	}

	info := pass.TypesInfo

	check := func(file *ast.File, curRange inspector.Cursor, assign *ast.AssignStmt, m, x ast.Expr) {

		tx := types.Unalias(info.TypeOf(x))
		var xmap bool
		switch typeparams.CoreType(tx).(type) {
		case *types.Map:
			xmap = true

		case *types.Signature:
			k, v, ok := assignableToIterSeq2(tx)
			if !ok {
				return
			}
			xmap = false

			tx = types.NewMap(k, v)

		default:
			return
		}

		var mrhs ast.Expr
		var mAssign token.Token
		if curPrev, ok := curRange.PrevSibling(); ok {
			if assign, ok := curPrev.Node().(*ast.AssignStmt); ok &&
				len(assign.Lhs) == 1 &&
				len(assign.Rhs) == 1 &&
				astutil.EqualSyntax(assign.Lhs[0], m) {
				mAssign = assign.Tok

				var newMap bool
				rhs := assign.Rhs[0]
				switch rhs := ast.Unparen(rhs).(type) {
				case *ast.CallExpr:
					if id, ok := ast.Unparen(rhs.Fun).(*ast.Ident); ok &&
						info.Uses[id] == builtinMake {

						newMap = true
					}
				case *ast.CompositeLit:
					if len(rhs.Elts) == 0 {

						newMap = true
					}
				}

				if newMap {
					trhs := info.TypeOf(rhs)

					if assign.Tok == token.DEFINE {

						if types.Identical(tx, trhs) {
							mrhs = rhs
						}
					} else {

						if types.AssignableTo(tx, trhs) {
							mrhs = rhs
						}
					}

					if xmap {
						mrhs = nil
					}
				}
			}
		}

		var funcName string
		if mrhs != nil {
			funcName = cond(xmap, "Clone", "Collect")
		} else {
			funcName = cond(xmap, "Copy", "Insert")
		}

		rng := curRange.Node()
		prefix, importEdits := refactor.AddImport(info, file, "maps", "maps", funcName, rng.Pos())
		var (
			newText    []byte
			start, end token.Pos
		)
		if mrhs != nil {

			curPrev, _ := curRange.PrevSibling()
			start, end = curPrev.Node().Pos(), rng.End()
			newText = fmt.Appendf(nil, "%s%s %s %s%s(%s)",
				allComments(file, start, end),
				astutil.Format(pass.Fset, m),
				mAssign.String(),
				prefix,
				funcName,
				astutil.Format(pass.Fset, x))
		} else {

			start, end = rng.Pos(), rng.End()
			newText = fmt.Appendf(nil, "%s%s%s(%s, %s)",
				allComments(file, start, end),
				prefix,
				funcName,
				astutil.Format(pass.Fset, m),
				astutil.Format(pass.Fset, x))
		}
		pass.Report(analysis.Diagnostic{
			Pos:     assign.Lhs[0].Pos(),
			End:     assign.Lhs[0].End(),
			Message: "Replace m[k]=v loop with maps." + funcName,
			SuggestedFixes: []analysis.SuggestedFix{{
				Message: "Replace m[k]=v loop with maps." + funcName,
				TextEdits: append(importEdits, []analysis.TextEdit{{
					Pos:     start,
					End:     end,
					NewText: newText,
				}}...),
			}},
		})

	}

	for curFile := range filesUsingGoVersion(pass, versions.Go1_23) {
		file := curFile.Node().(*ast.File)

		for curRange := range curFile.Preorder((*ast.RangeStmt)(nil)) {
			rng := curRange.Node().(*ast.RangeStmt)

			if rng.Tok == token.DEFINE &&
				rng.Key != nil &&
				rng.Value != nil &&
				isAssignBlock(rng.Body) {

				assign := rng.Body.List[0].(*ast.AssignStmt)

				usesKV := func(e ast.Expr) bool {
					k := info.Defs[rng.Key.(*ast.Ident)]
					v := info.Defs[rng.Value.(*ast.Ident)]
					for n := range ast.Preorder(e) {
						if id, ok := n.(*ast.Ident); ok {
							obj := info.Uses[id]
							if obj != nil &&
								(obj == k || obj == v) {
								return true
							}
						}
					}
					return false
				}

				if index, ok := assign.Lhs[0].(*ast.IndexExpr); ok &&
					len(assign.Lhs) == 1 &&
					astutil.EqualSyntax(rng.Key, index.Index) &&
					astutil.EqualSyntax(rng.Value, assign.Rhs[0]) &&
					!usesKV(index.X) {
					if tmap, ok := typeparams.CoreType(info.TypeOf(index.X)).(*types.Map); ok &&
						types.Identical(info.TypeOf(index), info.TypeOf(rng.Value)) &&
						types.Identical(tmap.Key(), info.TypeOf(rng.Key)) {

						check(file, curRange, assign, index.X, rng.X)
					}
				}
			}
		}
	}
	return nil, nil
}

func assignableToIterSeq2(t types.Type) (k, v types.Type, ok bool) {

	if is[*types.Named](t) {
		if !typesinternal.IsTypeNamed(t, "iter", "Seq2") {
			return
		}
		t = t.Underlying()
	}

	if t, ok := t.(*types.Signature); ok {

		if t.Params().Len() == 1 && t.Results().Len() == 0 {
			if yield, ok := t.Params().At(0).Type().(*types.Signature); ok {
				if yield.Params().Len() == 2 &&
					yield.Results().Len() == 1 &&
					types.Identical(yield.Results().At(0).Type(), builtinBool.Type()) {
					return yield.Params().At(0).Type(), yield.Params().At(1).Type(), true
				}
			}
		}
	}
	return
}

// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/assign/assign.go; DO NOT EDIT.

// Copyright 2013 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package assign

import (
	"go/ast"
	"go/token"
	"go/types"
	"reflect"
	"strings"

	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/astutil"
	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/refactor"
	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/typesinternal"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

const docText = `check for useless assignments

This checker reports assignments of the form x = x or a[i] = a[i].
These are almost always useless, and even when they aren't they are
usually a mistake.`

var Analyzer = &analysis.Analyzer{
	Name:     "assign",
	Doc:      docText,
	URL:      "https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/assign",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

func run(pass *analysis.Pass) (any, error) {
	var (
		inspect = pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
		info    = pass.TypesInfo
	)

	for curAssign := range inspect.Root().Preorder((*ast.AssignStmt)(nil)) {
		stmt := curAssign.Node().(*ast.AssignStmt)
		if stmt.Tok != token.ASSIGN {
			continue
		}
		if len(stmt.Lhs) != len(stmt.Rhs) {

			continue
		}

		var (
			exprs                    []string
			edits                    []analysis.TextEdit
			runStartLHS, runStartRHS token.Pos
		)
		for i, lhs := range stmt.Lhs {
			rhs := stmt.Rhs[i]
			isSelfAssign := false
			var le string

			if typesinternal.NoEffects(info, lhs) &&
				typesinternal.NoEffects(info, rhs) &&
				!isMapIndex(info, lhs) &&
				reflect.TypeOf(lhs) == reflect.TypeOf(rhs) {

				le = astutil.Format(pass.Fset, lhs)
				re := astutil.Format(pass.Fset, rhs)
				if le == re {
					isSelfAssign = true
				}
			}

			if isSelfAssign {
				exprs = append(exprs, le)
				if !runStartLHS.IsValid() {

					if i > 0 {
						runStartLHS = stmt.Lhs[i-1].End()
						runStartRHS = stmt.Rhs[i-1].End()
					} else {
						runStartLHS = lhs.Pos()
						runStartRHS = rhs.Pos()
					}
				}
			} else if runStartLHS.IsValid() {

				endLHS, endRHS := stmt.Lhs[i-1].End(), stmt.Rhs[i-1].End()
				if runStartLHS == stmt.Lhs[0].Pos() {
					endLHS, endRHS = lhs.Pos(), rhs.Pos()
				}
				edits = append(edits,
					analysis.TextEdit{Pos: runStartLHS, End: endLHS},
					analysis.TextEdit{Pos: runStartRHS, End: endRHS},
				)
				runStartLHS, runStartRHS = 0, 0
			}
		}

		if runStartLHS.IsValid() {
			last := len(stmt.Lhs) - 1
			edits = append(edits,
				analysis.TextEdit{Pos: runStartLHS, End: stmt.Lhs[last].End()},
				analysis.TextEdit{Pos: runStartRHS, End: stmt.Rhs[last].End()},
			)
		}

		if len(exprs) == 0 {
			continue
		}

		if len(exprs) == len(stmt.Lhs) {

			tokFile := pass.Fset.File(stmt.Pos())
			edits = refactor.DeleteStmt(tokFile, curAssign)
		}

		pass.Report(analysis.Diagnostic{
			Pos:     stmt.Pos(),
			Message: "self-assignment of " + strings.Join(exprs, ", "),
			SuggestedFixes: []analysis.SuggestedFix{{
				Message:   "Remove self-assignment",
				TextEdits: edits,
			}},
		})
	}

	return nil, nil
}

func isMapIndex(info *types.Info, e ast.Expr) bool {
	if idx, ok := ast.Unparen(e).(*ast.IndexExpr); ok {
		if typ := info.Types[idx.X].Type; typ != nil {
			_, ok := typ.Underlying().(*types.Map)
			return ok
		}
	}
	return false
}

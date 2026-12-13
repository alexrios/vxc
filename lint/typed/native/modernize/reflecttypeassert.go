// adapted from golang.org/x/tools@v0.52.0/go/analysis/passes/modernize/reflecttypeassert.go

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package modernize

import (
	"go/ast"
	"go/token"

	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/versions"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/analysis/analyzerutil"
	typeindexanalyzer "github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/analysis/typeindex"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/astutil"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/cursorutil"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/refactor"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/typesinternal"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/typesinternal/typeindex"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/edge"
)

var reflectTypeAssertAnalyzer = &analysis.Analyzer{
	Name: "reflecttypeassert",
	Doc:  docOf("reflecttypeassert"),
	Requires: []*analysis.Analyzer{
		inspect.Analyzer,
		typeindexanalyzer.Analyzer,
	},
	Run: reflecttypeassert,
	URL: "https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/modernize#hdr-Analyzer_reflecttypeassert",
}

func reflecttypeassert(pass *analysis.Pass) (any, error) {
	var (
		index = pass.ResultOf[typeindexanalyzer.Analyzer].(*typeindex.Index)
		info  = pass.TypesInfo

		valueInterface = index.Selection("reflect", "Value", "Interface")
	)

	for curCall := range index.Calls(valueInterface) {
		call := curCall.Node().(*ast.CallExpr)

		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			continue
		}

		if !typesinternal.IsTypeNamed(info.TypeOf(sel.X), "reflect", "Value") {
			continue
		}

		curOperand := cursorutil.UnparenEnclosing(curCall)
		if curOperand.ParentEdgeKind() != edge.TypeAssertExpr_X {
			continue
		}
		curAssert := curOperand.Parent()
		assert := curAssert.Node().(*ast.TypeAssertExpr)
		if assert.Type == nil {
			continue
		}

		curRHS := cursorutil.UnparenEnclosing(curAssert)
		if curRHS.ParentEdgeKind() != edge.AssignStmt_Rhs {
			continue
		}
		assign := curRHS.Parent().Node().(*ast.AssignStmt)
		if len(assign.Lhs) != 2 || len(assign.Rhs) != 1 ||
			(assign.Tok != token.ASSIGN && assign.Tok != token.DEFINE) {
			continue
		}

		file := astutil.EnclosingFile(curCall)
		if !analyzerutil.FileUsesGoVersion(pass, file, versions.Go1_25) {
			continue
		}

		prefix, importEdits := refactor.AddImport(info, file, "reflect", "reflect", "TypeAssert", assert.Pos())

		tstr := astutil.Format(pass.Fset, assert.Type)
		pass.Report(analysis.Diagnostic{
			Pos:     assert.Pos(),
			End:     assert.End(),
			Message: "Interface().(" + tstr + ") can be simplified using reflect.TypeAssert",
			SuggestedFixes: []analysis.SuggestedFix{{

				Message: "Replace Interface().(" + tstr + ") by reflect.TypeAssert[" + tstr + "]",

				TextEdits: append(importEdits,
					analysis.TextEdit{
						Pos:     assert.Pos(),
						End:     sel.X.Pos(),
						NewText: []byte(prefix + "TypeAssert[" + tstr + "]("),
					},
					analysis.TextEdit{
						Pos:     sel.X.End(),
						End:     assert.End(),
						NewText: []byte(")"),
					},
				),
			}},
		})
	}

	return nil, nil
}

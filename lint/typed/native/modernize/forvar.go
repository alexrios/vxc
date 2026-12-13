// adapted from golang.org/x/tools@v0.52.0/go/analysis/passes/modernize/forvar.go

// Copyright 2025 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package modernize

import (
	"go/ast"
	"go/token"

	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/versions"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/astutil"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/refactor"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
)

// ForVarAnalyzer is the forvar sub-analyzer of the modernize suite.
var ForVarAnalyzer = &analysis.Analyzer{
	Name:     "forvar",
	Doc:      docOf("forvar"),
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      forvar,
	URL:      "https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/modernize#hdr-Analyzer_forvar",
}

func forvar(pass *analysis.Pass) (any, error) {
	for curFile := range filesUsingGoVersion(pass, versions.Go1_22) {
		for curLoop := range curFile.Preorder((*ast.RangeStmt)(nil)) {
			loop := curLoop.Node().(*ast.RangeStmt)
			if loop.Tok != token.DEFINE {
				continue
			}
			isLoopVarRedecl := func(stmt ast.Stmt) bool {
				if assign, ok := stmt.(*ast.AssignStmt); ok &&
					assign.Tok == token.DEFINE &&
					len(assign.Lhs) == len(assign.Rhs) {

					for i, lhs := range assign.Lhs {
						if !astutil.EqualSyntax(lhs, assign.Rhs[i]) ||
							(!astutil.EqualSyntax(lhs, loop.Key) &&
								!astutil.EqualSyntax(lhs, loop.Value)) {
							return false
						}
					}
					return true
				}
				return false
			}

			for _, stmt := range loop.Body.List {
				if isLoopVarRedecl(stmt) {

				} else if ifstmt, ok := stmt.(*ast.IfStmt); ok &&
					ifstmt.Init != nil &&
					len(loop.Body.List) == 1 &&
					isLoopVarRedecl(ifstmt.Init) {

					stmt = ifstmt.Init
				} else {
					break
				}

				curStmt, _ := curLoop.FindNode(stmt)
				edits := refactor.DeleteStmt(pass.Fset.File(stmt.Pos()), curStmt)
				if len(edits) > 0 {
					pass.Report(analysis.Diagnostic{
						Pos:     stmt.Pos(),
						End:     stmt.End(),
						Message: "copying variable is unneeded",
						SuggestedFixes: []analysis.SuggestedFix{{
							Message:   "Remove unneeded redeclaration",
							TextEdits: edits,
						}},
					})
				}
			}
		}
	}
	return nil, nil
}

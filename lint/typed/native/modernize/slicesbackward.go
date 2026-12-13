// adapted from golang.org/x/tools@v0.52.0/go/analysis/passes/modernize/slicesbackward.go

// Copyright 2025 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package modernize

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/versions"
	typeindexanalyzer "github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/analysis/typeindex"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/astutil"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/refactor"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/typesinternal"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/typesinternal/typeindex"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/edge"
	"golang.org/x/tools/go/types/typeutil"
)

var slicesBackwardAnalyzer = &analysis.Analyzer{
	Name: "slicesbackward",
	Doc:  docOf("slicesbackward"),
	Requires: []*analysis.Analyzer{
		inspect.Analyzer,
		typeindexanalyzer.Analyzer,
	},
	Run: slicesbackward,
	URL: "https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/modernize#hdr-Analyzer_slicesbackward",
}

func slicesbackward(pass *analysis.Pass) (any, error) {

	if within(pass, "slices") {
		return nil, nil
	}

	var (
		info  = pass.TypesInfo
		index = pass.ResultOf[typeindexanalyzer.Analyzer].(*typeindex.Index)
	)

	for curFile := range filesUsingGoVersion(pass, versions.Go1_23) {
		file := curFile.Node().(*ast.File)

	nextLoop:
		for curLoop := range curFile.Preorder((*ast.ForStmt)(nil)) {
			loop := curLoop.Node().(*ast.ForStmt)

			init, ok := loop.Init.(*ast.AssignStmt)
			if !ok || !isSimpleAssign(init) {
				continue
			}

			if init.Tok != token.DEFINE {
				continue
			}
			indexIdent, ok := init.Lhs[0].(*ast.Ident)
			if !ok {
				continue
			}
			indexObj := info.ObjectOf(indexIdent).(*types.Var)

			binRHS, ok := init.Rhs[0].(*ast.BinaryExpr)
			if !ok || binRHS.Op != token.SUB {
				continue
			}
			if !isIntLiteral(info, binRHS.Y, 1) {
				continue
			}
			lenCall, ok := binRHS.X.(*ast.CallExpr)
			if !ok || typeutil.Callee(info, lenCall) != builtinLen {
				continue
			}
			if len(lenCall.Args) != 1 {
				continue
			}
			sliceExpr := lenCall.Args[0]
			if _, ok := info.TypeOf(sliceExpr).Underlying().(*types.Slice); !ok {
				continue
			}

			cond, ok := loop.Cond.(*ast.BinaryExpr)
			if !ok || cond.Op != token.GEQ {
				continue
			}
			if !astutil.EqualSyntax(cond.X, indexIdent) {
				continue
			}
			if !isZeroIntConst(info, cond.Y) {
				continue
			}

			dec, ok := loop.Post.(*ast.IncDecStmt)
			if !ok || dec.Tok != token.DEC {
				continue
			}
			if !astutil.EqualSyntax(dec.X, indexIdent) {
				continue
			}

			bodyCur := curLoop.Child(loop.Body)
			for curUse := range index.Uses(indexObj) {
				if !typesinternal.IsAssignedOrAddressTaken(info, curUse) {
					continue
				}
				if bodyCur.Contains(curUse) {
					continue nextLoop
				}
				if init.Tok == token.ASSIGN && !curLoop.Contains(curUse) {
					continue nextLoop
				}
			}

			var (
				firstSliceIdxAssign *ast.AssignStmt

				sliceIdxsReplace []*ast.IndexExpr

				sliceIdxs int

				otherUses int
			)
			for curUse := range index.Uses(indexObj) {
				if !bodyCur.Contains(curUse) {
					continue
				}

				if curUse.ParentEdgeKind() == edge.IndexExpr_Index {
					curIdx := curUse.Parent()
					if typesinternal.IsAssignedOrAddressTaken(info, curIdx) {
						continue nextLoop
					}
					idxExpr := curIdx.Node().(*ast.IndexExpr)
					if astutil.EqualSyntax(idxExpr.X, sliceExpr) {
						sliceIdxs++

						if firstSliceIdxAssign == nil && curIdx.ParentEdgeKind() == edge.AssignStmt_Rhs {
							assignStmt := curIdx.Parent().Node().(*ast.AssignStmt)
							if len(assignStmt.Lhs) == 1 && assignStmt.Tok == token.DEFINE &&
								len(loop.Body.List) > 0 && loop.Body.List[0] == assignStmt {

								firstSliceIdxAssign = assignStmt

								continue
							}
						}
						sliceIdxsReplace = append(sliceIdxsReplace, idxExpr)
						continue
					}
				}
				otherUses++
			}

			if sliceIdxs > 0 && !typesinternal.NoEffects(info, sliceExpr) {
				continue nextLoop
			}

			if otherUses == 0 && sliceIdxs == 0 {
				continue nextLoop
			}

			sliceStr := astutil.Format(pass.Fset, sliceExpr)
			prefix, edits := refactor.AddImport(info, file, "slices", "slices", "Backward", loop.Pos())
			elemName := chooseValueName(firstSliceIdxAssign, sliceStr)
			elemName = freshName(info, index, info.Scopes[loop], loop.Pos(), bodyCur, bodyCur, token.NoPos, elemName)

			for _, sx := range sliceIdxsReplace {
				edits = append(edits, analysis.TextEdit{
					Pos:     sx.Pos(),
					End:     sx.End(),
					NewText: []byte(elemName),
				})
			}

			if firstSliceIdxAssign != nil {
				edits = append(edits, analysis.TextEdit{
					Pos: firstSliceIdxAssign.Pos(),
					End: firstSliceIdxAssign.End(),
				})
			}

			var vars string
			if otherUses == 0 {

				vars = fmt.Sprintf("_, %s", elemName)
			} else if sliceIdxs == 0 {

				vars = indexIdent.Name
			} else {
				vars = fmt.Sprintf("%s, %s", indexIdent.Name, elemName)
			}
			header := fmt.Sprintf("%s := range %sBackward(%s)", vars, prefix, sliceStr)
			edits = append(edits, analysis.TextEdit{
				Pos:     loop.Init.Pos(),
				End:     loop.Post.End(),
				NewText: []byte(header),
			})

			pass.Report(analysis.Diagnostic{
				Pos:     loop.Init.Pos(),
				End:     loop.Post.End(),
				Message: "backward loop over slice can be modernized using slices.Backward",
				SuggestedFixes: []analysis.SuggestedFix{{
					Message:   fmt.Sprintf("Replace with range slices.Backward(%s)", sliceStr),
					TextEdits: edits,
				}},
			})
		}
	}
	return nil, nil
}

func chooseValueName(assign *ast.AssignStmt, sliceStr string) string {
	if assign != nil {
		return assign.Lhs[0].(*ast.Ident).Name
	}

	if token.IsIdentifier(sliceStr) && len(sliceStr) > 1 {
		if single, ok := strings.CutSuffix(sliceStr, "s"); ok && !token.IsKeyword(single) {
			return single
		}
		return sliceStr[:1]
	}
	return "v"
}

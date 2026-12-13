// adapted from golang.org/x/tools@v0.52.0/go/analysis/passes/modernize/embedlit.go

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package modernize

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/moreiters"
	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/versions"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/analysis/analyzerutil"
	typeindexanalyzer "github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/analysis/typeindex"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/astutil"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/typesinternal/typeindex"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/edge"
	"golang.org/x/tools/go/ast/inspector"
)

// EmbedLitAnalyzer is the embedlit sub-analyzer of the modernize suite.
var EmbedLitAnalyzer = &analysis.Analyzer{
	Name: "embedlit",
	Doc:  docOf("embedlit"),
	Requires: []*analysis.Analyzer{
		inspect.Analyzer,
		typeindexanalyzer.Analyzer,
	},
	Run: runEmbedLit,
	URL: "https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/modernize#hdr-Analyzer_embedlit",
}

func runEmbedLit(pass *analysis.Pass) (any, error) {
	var (
		inspect = pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
		index   = pass.ResultOf[typeindexanalyzer.Analyzer].(*typeindex.Index)
		info    = pass.TypesInfo
	)
	for curLit := range inspect.Root().Preorder((*ast.CompositeLit)(nil)) {
		if curLit.ParentEdgeKind() != edge.KeyValueExpr_Value {

			if !embedlitUnnest(pass, info, curLit) {
				err := embedlitCombine(pass, index, info, curLit)
				if err != nil {
					return nil, err
				}
			}
		}
	}
	return nil, nil
}

func embedlitUnnest(pass *analysis.Pass, info *types.Info, curLit inspector.Cursor) (reported bool) {
	var (
		lit         = curLit.Node().(*ast.CompositeLit)
		compLitType = info.TypeOf(lit)
	)

	var checkLit func(lit *ast.CompositeLit)
	checkLit = func(lit *ast.CompositeLit) {
		for i, elt := range lit.Elts {

			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				if innerLit := isEmbeddedFieldLit(info, compLitType, kv); innerLit != nil {

					closingPos := innerLit.Elts[len(innerLit.Elts)-1].End()
					file := astutil.EnclosingFile(curLit)

					if !analyzerutil.FileUsesGoVersion(pass, file, versions.Go1_27) {
						return
					}

					tokFile := pass.Fset.File(kv.Pos())
					fileEnd := token.Pos(tokFile.Base() + tokFile.Size())

					if !innerLit.Lbrace.IsValid() || !innerLit.Rbrace.IsValid() ||
						kv.Pos() > innerLit.Lbrace || closingPos > innerLit.Rbrace ||
						innerLit.Rbrace >= fileEnd {
						continue
					}

					if !moreiters.Empty(astutil.Comments(file, kv.Pos(), innerLit.Lbrace+1)) ||
						!moreiters.Empty(astutil.Comments(file, closingPos, innerLit.Rbrace+1)) {
						continue
					}

					startPos := kv.Pos()
					endPos := innerLit.Lbrace + 1

					lineOf := func(pos token.Pos) int {
						return tokFile.PositionFor(pos, false).Line
					}
					curLine := lineOf(kv.Pos())
					var prevLine int
					if i == 0 {

						prevLine = lineOf(lit.Lbrace)
					} else {
						prevLine = lineOf(lit.Elts[i-1].End())
					}

					if prevLine < curLine && curLine < tokFile.LineCount() &&
						lineOf(innerLit.Elts[0].Pos()) > curLine {
						lineStart := tokFile.LineStart(curLine)
						nextLineStart := tokFile.LineStart(curLine + 1)

						if moreiters.Empty(astutil.Comments(file, lineStart, nextLineStart)) {
							startPos = tokFile.LineStart(curLine)
							endPos = nextLineStart
						}
					}

					if startPos >= endPos || endPos > closingPos {
						continue
					}

					edits := []analysis.TextEdit{

						{

							Pos: startPos,
							End: endPos,
						},
						{

							Pos: closingPos,
							End: innerLit.Rbrace + 1,
						},
					}
					pass.Report(analysis.Diagnostic{
						Pos:     kv.Pos(),
						End:     innerLit.Lbrace + 1,
						Message: "embedded field type can be removed from struct literal",
						SuggestedFixes: []analysis.SuggestedFix{
							{
								Message:   fmt.Sprintf("Remove embedded field type %s", kv.Key.(*ast.Ident).Name),
								TextEdits: edits,
							},
						},
					})
					reported = true
					checkLit(innerLit)
				}
			}
		}
	}
	checkLit(lit)
	return reported
}

func embedlitCombine(pass *analysis.Pass, index *typeindex.Index, info *types.Info, curLit inspector.Cursor) error {
	compLit := curLit.Node().(*ast.CompositeLit)
	if !moreiters.Every(slices.Values(compLit.Elts), func(e ast.Expr) bool {
		return is[*ast.KeyValueExpr](e)
	}) {

		return nil
	}
	var (
		lhs *ast.Ident

		curStmt inspector.Cursor
	)
	switch curLit.ParentEdgeKind() {
	case edge.AssignStmt_Rhs:
		assign := curLit.Parent().Node().(*ast.AssignStmt)

		if len(assign.Lhs) != 1 {
			return nil
		}
		if id, ok := assign.Lhs[0].(*ast.Ident); ok {
			lhs = id
			curStmt = curLit.Parent()
		}
	case edge.ValueSpec_Values:
		spec := curLit.Parent().Node().(*ast.ValueSpec)

		if len(spec.Names) != 1 {
			return nil
		}
		lhs = spec.Names[0]
		if decl, ok := moreiters.First(curLit.Enclosing((*ast.DeclStmt)(nil))); ok {
			if gdecl, ok := decl.Node().(*ast.DeclStmt).Decl.(*ast.GenDecl); ok && len(gdecl.Specs) == 1 {
				curStmt = decl
			}
		}
	default:
		return nil
	}

	if lhs == nil || !curStmt.Valid() {
		return nil
	}

	var (
		compLitType = info.TypeOf(compLit)
		tObj        = info.ObjectOf(lhs)

		firstStmt, lastStmt  inspector.Cursor
		hasEmbeddedSelection bool
	)
	if compLitType == nil {
		return nil
	}

	var fieldPaths [][]int
	for _, elt := range compLit.Elts {
		k, ok := elt.(*ast.KeyValueExpr).Key.(*ast.Ident)
		if !ok {
			return nil
		}
		_, idx, _ := types.LookupFieldOrMethod(compLitType, true, pass.Pkg, k.Name)
		if len(idx) == 0 {
			return nil
		}
		fieldPaths = append(fieldPaths, idx)
	}

stmtloop:
	for {
		var ok bool
		curStmt, ok = curStmt.NextSibling()
		if !ok {
			break
		}

		assign, ok := curStmt.Node().(*ast.AssignStmt)
		if !ok || len(assign.Lhs) != 1 || assign.Tok != token.ASSIGN && assign.Tok != token.DEFINE {

			break
		}
		expr := assign.Lhs[0]
		sel, ok := expr.(*ast.SelectorExpr)
		if !ok {
			break
		}

		selXId, ok := sel.X.(*ast.Ident)
		if !ok {

			break
		}
		obj := info.ObjectOf(selXId)
		if obj != tObj {
			break
		}
		fieldObj, assignIdx, indirect := types.LookupFieldOrMethod(compLitType, true, pass.Pkg, sel.Sel.Name)
		fieldVar, ok := fieldObj.(*types.Var)
		if !ok || len(assignIdx) == 0 || indirect {
			break
		}

		if slices.ContainsFunc(fieldPaths, func(index []int) bool { return pathConflicts(index, assignIdx) }) {
			break
		}

		if fieldVar.Embedded() || len(assignIdx) > 1 {
			hasEmbeddedSelection = true
		}

		rhsCur := curStmt.ChildAt(edge.AssignStmt_Rhs, 0)
		if uses(index, rhsCur, tObj) {
			break
		}
		for c := range rhsCur.Preorder((*ast.Ident)(nil)) {
			id := c.Node().(*ast.Ident)

			if info.ObjectOf(id) == tObj {
				break stmtloop
			}

		}

		fieldPaths = append(fieldPaths, assignIdx)
		if !firstStmt.Valid() {
			firstStmt = curStmt
		}
		lastStmt = curStmt
	}

	if !firstStmt.Valid() || !hasEmbeddedSelection {

		return nil
	}

	file := astutil.EnclosingFile(curLit)

	if !analyzerutil.FileUsesGoVersion(pass, file, versions.Go1_27) {
		return nil
	}

	tokFile := pass.Fset.File(compLit.Rbrace)
	filename := tokFile.Name()
	src, err := pass.ReadFile(filename)
	if err != nil {
		return err
	}

	hasTrailingComma := false
	if len(compLit.Elts) > 0 {
		lastElt := compLit.Elts[len(compLit.Elts)-1]
		lastEltOffset := tokFile.Offset(lastElt.End())
		rbraceOffset := tokFile.Offset(compLit.Rbrace)
		span := bytes.Clone(src[lastEltOffset:rbraceOffset])

		for co := range astutil.Comments(file, lastElt.End(), compLit.Rbrace) {
			start := max(tokFile.Offset(co.Pos())-lastEltOffset, 0)
			end := min(tokFile.Offset(co.End())-lastEltOffset, len(span))
			if start < end {
				clear(span[start:end])
			}
		}
		hasTrailingComma = bytes.Contains(span, []byte(","))
	}
	var edits []analysis.TextEdit

	if len(compLit.Elts) > 0 && !hasTrailingComma {
		edits = append(edits, analysis.TextEdit{
			Pos:     compLit.Rbrace,
			End:     compLit.Rbrace + 1,
			NewText: []byte(","),
		})
	} else {
		edits = append(edits, analysis.TextEdit{
			Pos: compLit.Rbrace,
			End: compLit.Rbrace + 1,
		})
	}

	curStmt = firstStmt
	var prevStmt inspector.Cursor
	for {
		assign := curStmt.Node().(*ast.AssignStmt)
		expr := assign.Lhs[0]
		sel := expr.(*ast.SelectorExpr)

		edits = append(edits, analysis.TextEdit{
			Pos: assign.Pos(),
			End: sel.Sel.Pos(),
		})

		edits = append(edits, analysis.TextEdit{
			Pos:     expr.End(),
			End:     assign.TokPos + 1,
			NewText: []byte(":"),
		})

		if prevStmt.Valid() {
			edits = append(edits, analysis.TextEdit{
				Pos:     prevStmt.Node().End(),
				NewText: []byte(","),
			})
		}

		if curStmt == lastStmt {
			edits = append(edits, analysis.TextEdit{
				Pos:     assign.End(),
				NewText: []byte("}"),
			})
			break
		}
		prevStmt = curStmt
		curStmt, _ = curStmt.NextSibling()
	}

	pass.Report(analysis.Diagnostic{
		Pos:     curLit.Node().Pos(),
		End:     curLit.Node().End(),
		Message: "embedded field assignment can be moved to struct literal",
		SuggestedFixes: []analysis.SuggestedFix{
			{
				Message:   "Move embedded field assignment to struct literal",
				TextEdits: edits,
			},
		},
	})
	return nil
}

func isEmbeddedFieldLit(info *types.Info, topLevelType types.Type, kv *ast.KeyValueExpr) *ast.CompositeLit {
	obj := keyedField(info, kv)
	if obj == nil || !obj.Embedded() {
		return nil
	}
	lit, ok := kv.Value.(*ast.CompositeLit)
	if !ok || len(lit.Elts) == 0 {

		return nil
	}

	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			return nil
		}
		obj := keyedField(info, kv)
		if obj == nil {
			return nil
		}
		k := kv.Key.(*ast.Ident)

		parentObj, _, _ := types.LookupFieldOrMethod(topLevelType, true, obj.Pkg(), k.Name)
		if parentObj != obj {
			return nil
		}
	}
	return lit
}

func keyedField(info *types.Info, kv *ast.KeyValueExpr) *types.Var {
	k, ok := kv.Key.(*ast.Ident)
	if !ok {
		return nil
	}
	obj, ok := info.ObjectOf(k).(*types.Var)
	if !ok || !obj.IsField() {
		return nil
	}
	return obj
}

func pathConflicts(p1, p2 []int) bool {
	return (len(p1) >= len(p2) && slices.Equal(p1[:len(p2)], p2)) ||
		(len(p2) >= len(p1) && slices.Equal(p2[:len(p1)], p1))
}

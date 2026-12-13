// adapted from golang.org/x/tools@v0.52.0/go/analysis/passes/modernize/errorsastype.go

// Copyright 2025 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package modernize

import (
	"go/ast"
	"go/token"
	"go/types"

	"fmt"

	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/moreiters"
	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/versions"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/analysis/analyzerutil"
	typeindexanalyzer "github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/analysis/typeindex"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/astutil"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/refactor"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/typesinternal"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/typesinternal/typeindex"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ast/edge"
	"golang.org/x/tools/go/ast/inspector"
)

// ErrorsAsTypeAnalyzer is the errorsastype sub-analyzer of the modernize suite.
var ErrorsAsTypeAnalyzer = &analysis.Analyzer{
	Name:     "errorsastype",
	Doc:      docOf("errorsastype"),
	URL:      "https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/modernize#hdr-Analyzer_errorsastype",
	Requires: []*analysis.Analyzer{typeindexanalyzer.Analyzer},
	Run:      errorsastype,
}

func errorsastype(pass *analysis.Pass) (any, error) {
	var (
		index = pass.ResultOf[typeindexanalyzer.Analyzer].(*typeindex.Index)
		info  = pass.TypesInfo
	)

	for curCall := range index.Calls(index.Object("errors", "As")) {
		call := curCall.Node().(*ast.CallExpr)
		if len(call.Args) < 2 {
			continue
		}

		v, curDeclStmt, curIfStmt := canUseErrorsAsType(info, index, curCall)
		if v == nil {
			continue
		}

		file := astutil.EnclosingFile(curDeclStmt)
		if !analyzerutil.FileUsesGoVersion(pass, file, versions.Go1_26) {
			continue
		}

		var asIdent *ast.Ident
		switch n := ast.Unparen(call.Fun).(type) {
		case *ast.Ident:
			asIdent = n
		case *ast.SelectorExpr:
			asIdent = n.Sel
		default:
			panic("no Ident for errors.As")
		}

		qual := typesinternal.FileQualifier(file, pass.Pkg)
		errtype := types.TypeString(v.Type(), qual)

		ifScope := info.Scopes[curIfStmt.Node().(*ast.IfStmt)]
		negated := curCall.ParentEdgeKind() == edge.UnaryExpr_X
		okName := freshName(info, index, ifScope, v.Pos(), curCall, curIfStmt, token.NoPos, "ok")

		usesV := moreiters.Len(index.Uses(v)) > 1

		edits := append(

			refactor.DeleteStmt(pass.Fset.File(call.Fun.Pos()), curDeclStmt),

			analysis.TextEdit{

				Pos:     call.Pos(),
				End:     call.Pos(),
				NewText: fmt.Appendf(nil, "%s, %s := ", cond(usesV, v.Name(), "_"), okName),
			},
			analysis.TextEdit{

				Pos:     asIdent.Pos(),
				End:     asIdent.End(),
				NewText: fmt.Appendf(nil, "AsType[%s]", errtype),
			},
			analysis.TextEdit{

				Pos: call.Args[0].End(),
				End: call.Args[1].End(),
			},
			analysis.TextEdit{

				Pos:     call.End(),
				End:     call.End(),
				NewText: fmt.Appendf(nil, "; %s%s", cond(negated, "!", ""), okName),
			},
		)
		if negated {
			unaryExpr := curCall.Parent().Node().(*ast.UnaryExpr)

			edits = append(edits, analysis.TextEdit{
				Pos: unaryExpr.OpPos,
				End: unaryExpr.X.Pos(),
			})
		}

		pass.Report(analysis.Diagnostic{
			Pos:     call.Fun.Pos(),
			End:     call.Fun.End(),
			Message: fmt.Sprintf("errors.As can be simplified using AsType[%s]", errtype),
			SuggestedFixes: []analysis.SuggestedFix{{
				Message:   fmt.Sprintf("Replace errors.As with AsType[%s]", errtype),
				TextEdits: edits,
			}},
		})
	}
	return nil, nil
}

func canUseErrorsAsType(info *types.Info, index *typeindex.Index, curCall inspector.Cursor) (_ *types.Var, curDeclStmt, curIfStmt inspector.Cursor) {
	curCond := curCall
	if curCond.ParentEdgeKind() == edge.UnaryExpr_X {
		curCond = curCond.Parent()
	}
	if curCond.ParentEdgeKind() != edge.IfStmt_Cond {
		return
	}
	curIfStmt = curCond.Parent()
	ifStmt := curIfStmt.Node().(*ast.IfStmt)
	if ifStmt.Init != nil {
		return
	}
	unary, ok := curCall.Node().(*ast.CallExpr).Args[1].(*ast.UnaryExpr)
	if !ok || unary.Op != token.AND {
		return
	}
	id, ok := unary.X.(*ast.Ident)
	if !ok {
		return
	}
	v := info.Uses[id].(*types.Var)
	curDef, ok := index.Def(v)
	if !ok {
		return
	}

	for curUse := range index.Uses(v) {
		if !curIfStmt.Contains(curUse) {
			return
		}
	}
	if curDef.ParentEdgeKind() != edge.ValueSpec_Names {
		return
	}
	var (
		curSpec = curDef.Parent()
		curDecl = curSpec.Parent()
		spec    = curSpec.Node().(*ast.ValueSpec)
	)
	if len(spec.Names) != 1 || len(spec.Values) != 0 ||
		len(curDecl.Node().(*ast.GenDecl).Specs) != 1 {
		return
	}
	if curDecl.ParentEdgeKind() != edge.DeclStmt_Decl {
		return
	}

	if !types.AssignableTo(v.Type(), errorType) {
		return
	}

	return v, curDecl.Parent(), curIfStmt
}

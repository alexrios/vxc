// adapted from golang.org/x/tools@v0.52.0/go/analysis/passes/modernize/rangeint.go

// Copyright 2025 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package modernize

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"

	"github.com/versatile-sh/vxc/lint/typed/internal/checkexpr"
	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/versions"
	typeindexanalyzer "github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/analysis/typeindex"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/astutil"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/typeparams"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/typesinternal"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/typesinternal/typeindex"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
	"golang.org/x/tools/go/types/typeutil"
)

// RangeIntAnalyzer is the rangeint sub-analyzer of the modernize suite.
var RangeIntAnalyzer = &analysis.Analyzer{
	Name: "rangeint",
	Doc:  docOf("rangeint"),
	Requires: []*analysis.Analyzer{
		inspect.Analyzer,
		typeindexanalyzer.Analyzer,
	},
	Run: rangeint,
	URL: "https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/modernize#hdr-Analyzer_rangeint",
}

func rangeint(pass *analysis.Pass) (any, error) {
	typeindex := pass.ResultOf[typeindexanalyzer.Analyzer].(*typeindex.Index)

	for curFile := range filesUsingGoVersion(pass, versions.Go1_22) {
		for curLoop := range curFile.Preorder((*ast.ForStmt)(nil)) {
			checkRangeIntLoop(pass, typeindex, curFile, curLoop)
		}
	}
	return nil, nil
}

func checkRangeIntLoop(pass *analysis.Pass, typeindex *typeindex.Index, curFile, curLoop inspector.Cursor) {
	info := pass.TypesInfo
	loop := curLoop.Node().(*ast.ForStmt)

	init, ok := loop.Init.(*ast.AssignStmt)
	if !ok || !isSimpleAssign(init) || !is[*ast.Ident](init.Lhs[0]) || !isZeroIntConst(info, init.Rhs[0]) {
		return
	}
	index := init.Lhs[0].(*ast.Ident)

	compare, ok := loop.Cond.(*ast.BinaryExpr)
	if !ok || compare.Op != token.LSS || !astutil.EqualSyntax(compare.X, init.Lhs[0]) {
		return
	}

	limit := unwrapSliceLen(info, compare.Y)
	if !rangeIntLimitStable(info, typeindex, limit) {
		return
	}
	if !rangeIntValidIncrement(info, loop, compare) {
		return
	}

	v := info.ObjectOf(index).(*types.Var)
	switch v.Kind() {
	case types.PackageVar, types.ResultVar:
		return
	}

	used, ok := rangeIntBodyUse(info, curLoop, loop, v)
	if !ok {
		return
	}

	var edits []analysis.TextEdit
	if !used && init.Tok == token.DEFINE {
		edits = append(edits, analysis.TextEdit{
			Pos: index.Pos(),
			End: init.Rhs[0].Pos(),
		})
	}

	if init.Tok == token.ASSIGN && !rangeIntAssignedVarConfined(info, curLoop, loop, v) {
		return
	}

	if !rangeIntTypeSetIsInteger(v) {
		return
	}

	limit = unwrapSliceLen(info, limit)
	beforeLimit, afterLimit := rangeIntLimitConversion(pass, curFile, init, limit)

	pass.Report(analysis.Diagnostic{
		Pos:     init.Pos(),
		End:     loop.Post.End(),
		Message: "for loop can be modernized using range over int",
		SuggestedFixes: []analysis.SuggestedFix{{
			Message: fmt.Sprintf("Replace for loop with range %s",
				astutil.Format(pass.Fset, limit)),
			TextEdits: append(edits, []analysis.TextEdit{
				{
					Pos:     init.Rhs[0].Pos(),
					End:     limit.Pos(),
					NewText: []byte("range "),
				},
				{
					Pos:     limit.Pos(),
					End:     limit.Pos(),
					NewText: []byte(beforeLimit),
				},
				{
					Pos: limit.End(),
					End: loop.Post.End(),
				},
				{
					Pos:     limit.End(),
					End:     limit.End(),
					NewText: []byte(afterLimit),
				},
			}...),
		}},
	})
}

func unwrapSliceLen(info *types.Info, limit ast.Expr) ast.Expr {
	if call, ok := limit.(*ast.CallExpr); ok &&
		typeutil.Callee(info, call) == builtinLen &&
		is[*types.Slice](info.TypeOf(call.Args[0]).Underlying()) {
		return call.Args[0]
	}
	return limit
}

func rangeIntLimitStable(info *types.Info, typeindex *typeindex.Index, limit ast.Expr) bool {
	if info.Types[limit].Value != nil {
		return true
	}
	id, ok := limit.(*ast.Ident)
	if !ok {
		return false
	}
	v, ok := info.Uses[id].(*types.Var)
	if !ok || (v.Exported() && typesinternal.IsPackageLevel(v)) {
		return false
	}
	for cur := range typeindex.Uses(v) {
		if typesinternal.IsAssignedOrAddressTaken(info, cur) {
			return false
		}
	}
	return true
}

func rangeIntValidIncrement(info *types.Info, loop *ast.ForStmt, compare *ast.BinaryExpr) bool {
	if inc, ok := loop.Post.(*ast.IncDecStmt); ok &&
		inc.Tok == token.INC &&
		astutil.EqualSyntax(compare.X, inc.X) {
		return true
	}
	assign, ok := loop.Post.(*ast.AssignStmt)
	return ok &&
		assign.Tok == token.ADD_ASSIGN &&
		len(assign.Rhs) == 1 && isIntLiteral(info, assign.Rhs[0], 1) &&
		len(assign.Lhs) == 1 && astutil.EqualSyntax(compare.X, assign.Lhs[0])
}

func rangeIntBodyUse(info *types.Info, curLoop inspector.Cursor, loop *ast.ForStmt, v *types.Var) (used, ok bool) {
	for curID := range curLoop.Child(loop.Body).Preorder((*ast.Ident)(nil)) {
		id := curID.Node().(*ast.Ident)
		if info.Uses[id] == v {
			used = true
			if typesinternal.IsAssignedOrAddressTaken(info, curID) {
				return false, false
			}
		}
	}
	return used, true
}

func rangeIntAssignedVarConfined(info *types.Info, curLoop inspector.Cursor, loop *ast.ForStmt, v *types.Var) bool {
	ancestor := curLoop.Parent()
	for is[*ast.LabeledStmt](ancestor.Node()) {
		ancestor = ancestor.Parent()
	}
	for curID := range ancestor.Preorder((*ast.Ident)(nil)) {
		id := curID.Node().(*ast.Ident)
		if info.Uses[id] != v {
			continue
		}
		if id.Pos() > loop.End() {
			return false
		}
		for curDefer := range curID.Enclosing((*ast.DeferStmt)(nil)) {
			if curDefer.Node().Pos() > v.Pos() {
				return false
			}
		}
	}
	return true
}

func rangeIntTypeSetIsInteger(v *types.Var) bool {
	terms, err := typeparams.NormalTerms(v.Type())
	if err != nil {
		panic(fmt.Sprintf("internal error: cannot compute type set of loop var %v: %v", v, err))
	}
	if len(terms) == 0 {
		return true
	}
	u := terms[0].Type().Underlying()
	if !isInteger(u) {
		return false
	}
	for _, term := range terms[1:] {
		if !types.Identical(u, term.Type().Underlying()) {
			return false
		}
	}
	return true
}

func rangeIntLimitConversion(pass *analysis.Pass, curFile inspector.Cursor, init *ast.AssignStmt, limit ast.Expr) (beforeLimit, afterLimit string) {
	info := pass.TypesInfo
	if info.Types[limit].Value == nil {
		return "", ""
	}
	tVar := info.TypeOf(init.Rhs[0])
	file := curFile.Node().(*ast.File)

	qual := typesinternal.FileQualifier(file, pass.Pkg)
	beforeLimit, afterLimit = fmt.Sprintf("%s(", types.TypeString(tVar, qual)), ")"
	info2 := &types.Info{Types: make(map[ast.Expr]types.TypeAndValue)}
	if checkexpr.Check(pass.Fset, pass.Pkg, limit.Pos(), limit, info2) != nil {
		return beforeLimit, afterLimit
	}
	tLimit := info2.TypeOf(limit)
	if !isInteger(tLimit) {
		return beforeLimit, afterLimit
	}
	if init.Tok != token.ASSIGN {
		tLimit = types.Default(tLimit)
	}
	if types.AssignableTo(tLimit, tVar) {
		return "", ""
	}
	return beforeLimit, afterLimit
}

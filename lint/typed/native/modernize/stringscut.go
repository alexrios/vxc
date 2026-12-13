// adapted from golang.org/x/tools@v0.52.0/go/analysis/passes/modernize/stringscut.go

// Copyright 2025 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package modernize

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"iter"
	"strconv"
	"strings"

	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/moreiters"
	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/versions"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/analysis/analyzerutil"
	typeindexanalyzer "github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/analysis/typeindex"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/astutil"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/typesinternal"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/typesinternal/typeindex"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/edge"
	"golang.org/x/tools/go/ast/inspector"
	"golang.org/x/tools/go/types/typeutil"
)

// StringsCutAnalyzer is the stringscut sub-analyzer of the modernize suite.
var StringsCutAnalyzer = &analysis.Analyzer{
	Name: "stringscut",
	Doc:  docOf("stringscut"),
	Requires: []*analysis.Analyzer{
		inspect.Analyzer,
		typeindexanalyzer.Analyzer,
	},
	Run: stringscut,
	URL: "https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/modernize#hdr-Analyzer_stringscut",
}

func stringscut(pass *analysis.Pass) (any, error) {
	var (
		index = pass.ResultOf[typeindexanalyzer.Analyzer].(*typeindex.Index)
		info  = pass.TypesInfo
	)

	candidates := []types.Object{
		index.Object("strings", "Index"),
		index.Object("strings", "IndexByte"),
		index.Object("bytes", "Index"),
		index.Object("bytes", "IndexByte"),
		index.Object("strings", "LastIndex"),
		index.Object("strings", "LastIndexByte"),
		index.Object("bytes", "LastIndex"),
		index.Object("bytes", "LastIndexByte"),
	}

	stringsplitCut(pass, index)

	scopeFixCount := make(map[*types.Scope]int)

	for _, obj := range candidates {

	nextcall:
		for curCall := range index.Calls(obj) {
			file := astutil.EnclosingFile(curCall)

			if !analyzerutil.FileUsesGoVersion(pass, file, versions.Go1_18) {
				continue
			}
			indexCall := curCall.Node().(*ast.CallExpr)
			if len(indexCall.Args) != 2 {

				continue
			}
			obj := typeutil.Callee(info, indexCall)
			if obj == nil {
				continue
			}
			cutName := cond(obj.Name()[0] == 'L', "CutLast", "Cut")

			var (
				iIdent *ast.Ident
				iType  ast.Expr
			)
			switch ek, idx := curCall.ParentEdge(); ek {
			case edge.ValueSpec_Values:

				spec := curCall.Parent().Node().(*ast.ValueSpec)
				if len(spec.Names) != 1 {
					continue
				}
				curName := curCall.Parent().ChildAt(edge.ValueSpec_Names, idx)
				iIdent = curName.Node().(*ast.Ident)
				iType = spec.Type
			case edge.AssignStmt_Rhs:

				assign := curCall.Parent().Node().(*ast.AssignStmt)
				if len(assign.Lhs) != 1 {
					continue
				}
				curLHS := curCall.Parent().ChildAt(edge.AssignStmt_Lhs, idx)
				iIdent, _ = curLHS.Node().(*ast.Ident)
			}

			if iIdent == nil {
				continue
			}

			iObj := info.ObjectOf(iIdent)
			if iObj == nil {
				continue
			}

			var (
				s      = indexCall.Args[0]
				substr = indexCall.Args[1]
			)

			if !indexArgValid(info, index, s, indexCall.Pos()) ||
				!indexArgValid(info, index, substr, indexCall.Pos()) {
				continue nextcall
			}

			negative, nonnegative, beforeSlice, afterSlice := checkIdxUses(pass.TypesInfo, index.Uses(iObj), s, substr, iObj)

			if negative == nil && nonnegative == nil && beforeSlice == nil && afterSlice == nil {
				continue
			}

			isContains := (len(negative) > 0 || len(nonnegative) > 0) && len(beforeSlice) == 0 && len(afterSlice) == 0

			if !isContains && cutName == "CutLast" &&
				!analyzerutil.FileUsesGoVersion(pass, file, versions.Go1_27) {
				continue
			}

			enclosingBlock, ok := moreiters.First(curCall.Enclosing((*ast.BlockStmt)(nil)))
			if !ok {
				continue
			}
			scope := iObj.Parent()

			lastStmtCur, _ := enclosingBlock.LastChild()
			lastStmt := lastStmtCur.Node()

			fresh := func(preferred string) string {
				return freshName(info, index, scope, lastStmt.End(), lastStmtCur, enclosingBlock, iIdent.Pos(), preferred)
			}

			var okVarName, beforeVarName, afterVarName, foundVarName string
			if isContains {
				foundVarName = fresh("found")
			} else {
				okVarName = fresh("ok")
				beforeVarName = fresh("before")
				afterVarName = fresh("after")
			}

			if scopeFixCount[scope] > 0 {
				suffix := scopeFixCount[scope] - 1
				if isContains {
					foundVarName = fresh(fmt.Sprintf("%s%d", foundVarName, suffix))
				} else {
					okVarName = fresh(fmt.Sprintf("%s%d", okVarName, suffix))
					beforeVarName = fresh(fmt.Sprintf("%s%d", beforeVarName, suffix))
					afterVarName = fresh(fmt.Sprintf("%s%d", afterVarName, suffix))
				}
			}

			if len(negative) == 0 && len(nonnegative) == 0 {
				okVarName = "_"
			}
			if len(beforeSlice) == 0 {
				beforeVarName = "_"
			}
			if len(afterSlice) == 0 {
				afterVarName = "_"
			}

			var edits []analysis.TextEdit
			if iType != nil {

				edits = append(edits, analysis.TextEdit{
					Pos: iType.Pos(),
					End: iType.End(),
				})
			}
			replace := func(exprs []ast.Expr, new string) {
				for _, expr := range exprs {
					edits = append(edits, analysis.TextEdit{
						Pos:     expr.Pos(),
						End:     expr.End(),
						NewText: []byte(new),
					})
				}
			}

			indexCallID := typesinternal.UsedIdent(info, indexCall.Fun)
			replacedFunc := cutName
			if isContains {
				replacedFunc = "Contains"
				replace(negative, "!"+foundVarName)
				replace(nonnegative, foundVarName)

				edits = append(edits, analysis.TextEdit{
					Pos:     iIdent.Pos(),
					End:     iIdent.End(),
					NewText: []byte(foundVarName),
				}, analysis.TextEdit{
					Pos:     indexCallID.Pos(),
					End:     indexCallID.End(),
					NewText: []byte("Contains"),
				})
			} else {
				replace(negative, "!"+okVarName)
				replace(nonnegative, okVarName)
				replace(beforeSlice, beforeVarName)
				replace(afterSlice, afterVarName)

				edits = append(edits, analysis.TextEdit{
					Pos:     iIdent.Pos(),
					End:     iIdent.End(),
					NewText: fmt.Appendf(nil, "%s, %s, %s", beforeVarName, afterVarName, okVarName),
				}, analysis.TextEdit{
					Pos:     indexCallID.Pos(),
					End:     indexCallID.End(),
					NewText: []byte(cutName),
				})
			}

			if strings.HasSuffix(obj.Name(), "Byte") {
				switch obj.Pkg().Name() {
				case "strings":
					searchByteVal := info.Types[substr].Value
					if searchByteVal == nil {

						edits = append(edits, []analysis.TextEdit{
							{
								Pos:     substr.Pos(),
								NewText: []byte("string([]byte{"),
							},
							{
								Pos:     substr.End(),
								NewText: []byte("})"),
							},
						}...)
					} else {

						val, _ := constant.Int64Val(searchByteVal)

						edits = append(edits, analysis.TextEdit{
							Pos:     substr.Pos(),
							End:     substr.End(),
							NewText: strconv.AppendQuote(nil, string([]byte{byte(val & 0xff)})),
						})
					}
				case "bytes":

					edits = append(edits, []analysis.TextEdit{
						{
							Pos:     substr.Pos(),
							NewText: []byte("[]byte{"),
						},
						{
							Pos:     substr.End(),
							NewText: []byte("}"),
						},
					}...)
				}
			}
			scopeFixCount[scope]++
			pass.Report(analysis.Diagnostic{
				Pos: indexCall.Fun.Pos(),
				End: indexCall.Fun.End(),
				Message: fmt.Sprintf("%s.%s can be simplified using %s.%s",
					obj.Pkg().Name(), obj.Name(), obj.Pkg().Name(), replacedFunc),
				Category: "stringscut",
				SuggestedFixes: []analysis.SuggestedFix{{
					Message:   fmt.Sprintf("Simplify %s.%s call using %s.%s", obj.Pkg().Name(), obj.Name(), obj.Pkg().Name(), replacedFunc),
					TextEdits: edits,
				}},
			})
		}
	}

	return nil, nil
}

func stringsplitCut(pass *analysis.Pass, index *typeindex.Index) {
	info := pass.TypesInfo

	for obj, expectedArgs := range map[types.Object]int{
		index.Object("strings", "Split"):  2,
		index.Object("strings", "SplitN"): 3,
	} {
		for curCall := range index.Calls(obj) {
			callExpr := curCall.Node().(*ast.CallExpr)
			if len(callExpr.Args) != expectedArgs {

				continue
			}

			if expectedArgs == 3 && !isIntLiteral(info, callExpr.Args[2], 2) {
				continue
			}

			sepTV := info.Types[callExpr.Args[1]]
			if sepTV.Value == nil || constant.StringVal(sepTV.Value) == "" {
				continue
			}

			if curCall.ParentEdgeKind() != edge.IndexExpr_X {
				continue
			}
			parent := curCall.Parent()
			indexExpr := parent.Node().(*ast.IndexExpr)

			if !isZeroIntConst(info, indexExpr.Index) {
				continue
			}

			if parent.ParentEdgeKind() != edge.AssignStmt_Rhs {
				continue
			}
			assign := parent.Parent().Node().(*ast.AssignStmt)
			if assign.Tok != token.DEFINE || len(assign.Lhs) != 1 {
				continue
			}

			lhsIdent, ok := assign.Lhs[0].(*ast.Ident)
			if !ok || lhsIdent.Name == "_" {
				continue
			}

			if !analyzerutil.FileUsesGoVersion(pass, astutil.EnclosingFile(curCall), versions.Go1_18) {
				continue
			}

			callFunIdent := typesinternal.UsedIdent(info, callExpr.Fun)

			var edits []analysis.TextEdit

			edits = append(edits, analysis.TextEdit{
				Pos:     lhsIdent.End(),
				End:     lhsIdent.End(),
				NewText: []byte(", _, _"),
			})

			edits = append(edits, analysis.TextEdit{
				Pos:     callFunIdent.Pos(),
				End:     callFunIdent.End(),
				NewText: []byte("Cut"),
			})

			if expectedArgs == 3 {
				edits = append(edits, analysis.TextEdit{
					Pos: callExpr.Args[1].End(),
					End: callExpr.Rparen,
				})
			}

			edits = append(edits, analysis.TextEdit{
				Pos: indexExpr.Lbrack,
				End: indexExpr.End(),
			})

			pass.Report(analysis.Diagnostic{
				Pos:      callExpr.Fun.Pos(),
				End:      callExpr.Fun.End(),
				Message:  fmt.Sprintf("strings.%s call can be simplified using strings.Cut", obj.Name()),
				Category: "stringscut",
				SuggestedFixes: []analysis.SuggestedFix{{
					Message:   fmt.Sprintf("Simplify strings.%s call using strings.Cut", obj.Name()),
					TextEdits: edits,
				}},
			})
		}
	}
}

func indexArgValid(info *types.Info, index *typeindex.Index, expr ast.Expr, afterPos token.Pos) bool {
	tv := info.Types[expr]
	if tv.Value != nil {
		return true
	}
	switch expr := expr.(type) {
	case *ast.CallExpr:
		return types.Identical(tv.Type, byteSliceType) &&
			info.Types[expr.Fun].IsType() &&
			indexArgValid(info, index, expr.Args[0], afterPos)
	case *ast.Ident:
		for use := range index.Uses(info.Uses[expr]) {
			if typesinternal.IsAssignedOrAddressTaken(info, use) {
				return false
			}
		}
		return true
	default:

		return false
	}
}

func checkIdxUses(info *types.Info, uses iter.Seq[inspector.Cursor], s, substr ast.Expr, iObj types.Object) (negative, nonnegative, beforeSlice, afterSlice []ast.Expr) {
	requireGuard := true
	if l := constSubstrLen(info, substr); l != -1 && l != 1 {
		requireGuard = false
	}

	use := func(cur inspector.Cursor) bool {
		ek := cur.ParentEdgeKind()
		n := cur.Parent().Node()
		switch ek {
		case edge.BinaryExpr_X, edge.BinaryExpr_Y:
			check := n.(*ast.BinaryExpr)
			switch checkIdxComparison(info, check, iObj) {
			case -1:
				negative = append(negative, check)
				return true
			case 1:
				nonnegative = append(nonnegative, check)
				return true
			}

			if slice, ok := cur.Parent().Parent().Node().(*ast.SliceExpr); ok &&
				sameObject(info, s, slice.X) &&
				slice.Max == nil {
				if isBeforeSlice(info, ek, slice) && (!requireGuard || isSliceIndexGuarded(info, cur, iObj)) {
					beforeSlice = append(beforeSlice, slice)
					return true
				} else if isAfterSlice(info, ek, slice, substr) && (!requireGuard || isSliceIndexGuarded(info, cur, iObj)) {
					afterSlice = append(afterSlice, slice)
					return true
				}
			}
		case edge.SliceExpr_Low, edge.SliceExpr_High:
			slice := n.(*ast.SliceExpr)

			if sameObject(info, s, slice.X) && slice.Max == nil {
				if isBeforeSlice(info, ek, slice) && (!requireGuard || isSliceIndexGuarded(info, cur, iObj)) {
					beforeSlice = append(beforeSlice, slice)
					return true
				} else if isAfterSlice(info, ek, slice, substr) && (!requireGuard || isSliceIndexGuarded(info, cur, iObj)) {
					afterSlice = append(afterSlice, slice)
					return true
				}
			}
		}
		return false
	}

	for curIdent := range uses {
		if !use(curIdent) {
			return nil, nil, nil, nil
		}
	}
	return negative, nonnegative, beforeSlice, afterSlice
}

func checkIdxComparison(info *types.Info, check *ast.BinaryExpr, iObj types.Object) int {
	isI := func(e ast.Expr) bool {
		id, ok := e.(*ast.Ident)
		return ok && info.Uses[id] == iObj
	}
	if !isI(check.X) && !isI(check.Y) {
		return 0
	}

	op, y := check.Op, check.Y
	if info.Types[check.X].Value != nil {
		op, y = flip(op), check.X
	}

	yIsInt := func(k int64) bool {
		return isIntLiteral(info, y, k)
	}

	if op == token.LSS && yIsInt(0) ||
		op == token.EQL && yIsInt(-1) ||
		op == token.LEQ && yIsInt(-1) {
		return -1
	}

	if op == token.GEQ && yIsInt(0) ||
		op == token.NEQ && yIsInt(-1) ||
		op == token.GTR && yIsInt(-1) {
		return +1
	}

	return 0
}

func flip(op token.Token) token.Token {
	switch op {
	case token.EQL:
		return token.EQL
	case token.GEQ:
		return token.LEQ
	case token.GTR:
		return token.LSS
	case token.LEQ:
		return token.GEQ
	case token.LSS:
		return token.GTR
	}
	return op
}

func isBeforeSlice(info *types.Info, ek edge.Kind, slice *ast.SliceExpr) bool {
	return ek == edge.SliceExpr_High && (slice.Low == nil || isZeroIntConst(info, slice.Low))
}

func constSubstrLen(info *types.Info, substr ast.Expr) int {

	if call, ok := substr.(*ast.CallExpr); ok {
		tv := info.Types[call.Fun]
		if tv.IsType() && types.Identical(tv.Type, byteSliceType) {

			substr = call.Args[0]
		}
	}
	substrVal := info.Types[substr].Value
	if substrVal != nil {
		switch substrVal.Kind() {
		case constant.String:
			return len(constant.StringVal(substrVal))
		case constant.Int:

			return 1
		}
	}
	return -1
}

func isAfterSlice(info *types.Info, ek edge.Kind, slice *ast.SliceExpr, substr ast.Expr) bool {
	lowExpr, ok := slice.Low.(*ast.BinaryExpr)
	if !ok || slice.High != nil {
		return false
	}

	isLenCall := func(expr ast.Expr) bool {
		call, ok := expr.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return false
		}
		return sameObject(info, substr, call.Args[0]) && typeutil.Callee(info, call) == builtinLen
	}

	substrLen := constSubstrLen(info, substr)

	switch ek {
	case edge.BinaryExpr_X:
		kVal := info.Types[lowExpr.Y].Value
		if kVal == nil {

			return lowExpr.Op == token.ADD && isLenCall(lowExpr.Y)
		} else {

			kInt, ok := constant.Int64Val(kVal)
			return ok && substrLen == int(kInt)
		}
	case edge.BinaryExpr_Y:
		kVal := info.Types[lowExpr.X].Value
		if kVal == nil {

			return lowExpr.Op == token.ADD && isLenCall(lowExpr.X)
		} else {

			kInt, ok := constant.Int64Val(kVal)
			return ok && substrLen == int(kInt)
		}
	}
	return false
}

func isSliceIndexGuarded(info *types.Info, cur inspector.Cursor, iObj types.Object) bool {
	for anc := range cur.Enclosing() {
		switch anc.ParentEdgeKind() {
		case edge.IfStmt_Body, edge.IfStmt_Else:
			ifStmt := anc.Parent().Node().(*ast.IfStmt)
			check := condChecksIdx(info, ifStmt.Cond, iObj)
			if anc.ParentEdgeKind() == edge.IfStmt_Else {
				check = -check
			}
			if check > 0 {
				return true
			}
			if check < 0 {
				return false
			}
		case edge.BlockStmt_List:

			for sib, ok := anc.PrevSibling(); ok; sib, ok = sib.PrevSibling() {
				ifStmt, ok := sib.Node().(*ast.IfStmt)
				if ok && condChecksIdx(info, ifStmt.Cond, iObj) < 0 && bodyTerminates(ifStmt.Body) {
					return true
				}
			}
		case edge.FuncDecl_Body, edge.FuncLit_Body:
			return false
		}
	}
	return false
}

func condChecksIdx(info *types.Info, cond ast.Expr, iObj types.Object) int {
	binExpr, ok := cond.(*ast.BinaryExpr)
	if !ok {
		return 0
	}
	return checkIdxComparison(info, binExpr, iObj)
}

func bodyTerminates(block *ast.BlockStmt) bool {
	if len(block.List) == 0 {
		return false
	}
	last := block.List[len(block.List)-1]
	switch last.(type) {
	case *ast.ReturnStmt, *ast.BranchStmt:
		return true
	}
	return false
}

func sameObject(info *types.Info, expr1, expr2 ast.Expr) bool {
	if ident1, ok := expr1.(*ast.Ident); ok {
		if ident2, ok := expr2.(*ast.Ident); ok {
			uses1, ok1 := info.Uses[ident1]
			uses2, ok2 := info.Uses[ident2]
			return ok1 && ok2 && uses1 == uses2
		}
	}
	return false
}

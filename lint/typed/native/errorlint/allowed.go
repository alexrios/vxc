package errorlint

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"
	"sync"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

type allowPair struct {
	Err string
	Fun string
}

type allowList struct {
	exact     map[string]map[string]bool
	wildcards []allowPair
}

var defaults = sync.OnceValue(func() *allowList { return buildAllowList(defaultAllowed, defaultWildcards) })

func buildAllowList(exact, wildcards []allowPair) *allowList {
	a := &allowList{exact: map[string]map[string]bool{}}
	for _, p := range exact {
		if a.exact[p.Err] == nil {
			a.exact[p.Err] = map[string]bool{}
		}
		a.exact[p.Err][p.Fun] = true
	}
	a.wildcards = append([]allowPair(nil), wildcards...)
	return a
}

func settingsAllowPairs(in []typedapi.ErrorlintAllowed) []allowPair {
	out := make([]allowPair, 0, len(in))
	for _, p := range in {
		out = append(out, allowPair{Err: p.Err, Fun: p.Fun})
	}
	return out
}

func newAllowList(s typedapi.ErrorlintSettings) *allowList {
	if len(s.AllowedErrors) == 0 && len(s.AllowedErrorsWildcard) == 0 {
		return nil
	}
	exact := append(settingsAllowPairs(s.AllowedErrors), defaultAllowed...)
	wildcards := append(append([]allowPair(nil), defaultWildcards...), settingsAllowPairs(s.AllowedErrorsWildcard)...)
	return buildAllowList(exact, wildcards)
}

func (a *allowList) errAndFunc(err, fun string) bool {
	if a.exact[err][fun] {
		return true
	}
	for _, w := range a.wildcards {
		if strings.HasPrefix(fun, w.Fun) && strings.HasPrefix(err, w.Err) {
			return true
		}
	}
	return false
}

func (a *allowList) comparison(info *typesInfoExt, x, y ast.Expr) bool {
	var errName string
	var calls []*ast.CallExpr
	for _, expr := range []ast.Expr{x, y} {
		switch t := expr.(type) {
		case *ast.SelectorExpr:
			errName = selectorName(info, t)
		case *ast.Ident:
			calls = assigningCalls(info, t, map[types.Object]bool{})
		case *ast.CallExpr:
			calls = append(calls, t)
		}
	}
	if errName == "" || len(calls) == 0 {
		return false
	}
	for _, call := range calls {
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		name := selectorName(info, sel)
		if s, ok := info.TypesInfo.Selections[sel]; ok {
			name = fmt.Sprintf("(%s).%s", s.Recv(), s.Obj().Name())
		}
		if !a.errAndFunc(errName, name) {
			return false
		}
	}
	return true
}

func (a *allowList) filter(info *typesInfoExt, lints []analysis.Diagnostic) []analysis.Diagnostic {
	if a == nil {
		return lints
	}
	out := lints[:0]
	for _, d := range lints {
		switch n := nodeAt(info, d.Pos).(type) {
		case *ast.BinaryExpr:
			if a.comparison(info, n.X, n.Y) {
				continue
			}
		case *ast.CaseClause:
			clause := a.firstDisallowed(info, info.nodeParent[info.nodeParent[n]].(*ast.SwitchStmt))
			if clause == nil {
				continue
			}
			d.Pos = clause.Pos()
		}
		out = append(out, d)
	}
	return out
}

func (a *allowList) firstDisallowed(info *typesInfoExt, sw *ast.SwitchStmt) *ast.CaseClause {
	for _, stmt := range sw.Body.List {
		clause := stmt.(*ast.CaseClause)
		for _, e := range clause.List {
			if id, ok := e.(*ast.Ident); ok && id.Name == "nil" {
				continue
			}
			if !a.comparison(info, sw.Tag, e) {
				return clause
			}
		}
	}
	return nil
}

func nodeAt(info *typesInfoExt, pos token.Pos) ast.Node {
	for n := range info.nodeParent {
		switch t := n.(type) {
		case *ast.BinaryExpr:
			if t.Pos() == pos && (t.Op == token.EQL || t.Op == token.NEQ) {
				return t
			}
		case *ast.CaseClause:
			if t.Pos() == pos {
				if sw, ok := info.nodeParent[info.nodeParent[t]].(*ast.SwitchStmt); ok && sw.Tag != nil {
					return t
				}
			}
		}
	}
	return nil
}

func assigningCalls(info *typesInfoExt, subject *ast.Ident, visited map[types.Object]bool) []*ast.CallExpr {
	if subject.Obj == nil {
		return nil
	}
	sobj := info.TypesInfo.ObjectOf(subject)
	if visited[sobj] {
		return nil
	}
	visited[sobj] = true
	var identifiers []*ast.Ident
	for _, ident := range info.identifiersForObject[sobj] {
		if subject.Pos() != ident.Pos() {
			identifiers = append(identifiers, ident)
		}
	}
	var callExprs []*ast.CallExpr
	for _, ident := range identifiers {
		assignment, ok := info.nodeParent[ident].(*ast.AssignStmt)
		if !ok {
			continue
		}
		assigningExpr := assignment.Rhs[0]
		if len(assignment.Lhs) == len(assignment.Rhs) {
			for i, lhs := range assignment.Lhs {
				if id, ok := lhs.(*ast.Ident); ok && subject.Name == id.Name {
					assigningExpr = assignment.Rhs[i]
					break
				}
			}
		}
		switch assignT := assigningExpr.(type) {
		case *ast.CallExpr:
			callExprs = append(callExprs, assignT)
		case *ast.Ident:
			if assignT.Obj == subject.Obj {
				continue
			}
			callExprs = append(callExprs, assigningCalls(info, assignT, visited)...)
		}
	}
	return callExprs
}

func selectorName(info *typesInfoExt, sel *ast.SelectorExpr) string {
	o := info.TypesInfo.Uses[sel.Sel]
	return fmt.Sprintf("%s.%s", o.Pkg().Path(), o.Name())
}

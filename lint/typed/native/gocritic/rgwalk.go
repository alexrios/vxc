package gocritic

import (
	"fmt"
	"go/ast"

	"golang.org/x/tools/go/ast/edge"
	"golang.org/x/tools/go/ast/inspector"
)

type rgRule struct {
	check rgChecker
	nodes []ast.Node
}

func rule(check rgChecker, nodes ...ast.Node) rgRule {
	return rgRule{check, nodes}
}

type rgWalk struct {
	nodes  []ast.Node
	byKind [rgKinds][]func(*rgRun, ast.Node)
	ready  bool
}

func (w *rgWalk) add(rule rgRule, warn func(Warning)) walker {
	if !w.ready {
		w.ready = true
		w.nodes = []ast.Node{(*ast.IndexListExpr)(nil), (*ast.FieldList)(nil)}
	}
	var found rgRun
	check := func(r *rgRun, n ast.Node) {
		r.reports = found.reports
		rule.check(r, n)
		found.reports = r.reports
	}
	for _, node := range rule.nodes {
		k := rgKind(node)
		if k < 0 {
			panic(fmt.Sprintf("gocritic: ruleguard rule on unsupported node %T", node))
		}
		if w.byKind[k] == nil {
			w.nodes = append(w.nodes, node)
		}
		w.byKind[k] = append(w.byKind[k], check)
	}
	return fileWalker(func(*ast.File) {
		found.flush(warn)
		found.reports = nil
	})
}

func (w *rgWalk) walk(file inspector.Cursor, r *rgRun) {
	if len(w.nodes) == 0 {
		return
	}
	file.Inspect(w.nodes, func(cur inspector.Cursor) bool {
		switch n := cur.Node().(type) {
		case *ast.IndexListExpr:
			return false
		case *ast.FieldList:
			kind, _ := cur.ParentEdge()
			return kind != edge.FuncType_TypeParams && kind != edge.TypeSpec_TypeParams
		default:
			if k := rgKind(n); k >= 0 {
				for _, check := range w.byKind[k] {
					check(r, n)
				}
			}
			return true
		}
	})
}

const rgKinds = 20

func rgKind(n ast.Node) int {
	switch n.(type) {
	case *ast.AssignStmt:
		return 0
	case *ast.BinaryExpr:
		return 1
	case *ast.BlockStmt:
		return 2
	case *ast.BranchStmt:
		return 3
	case *ast.CallExpr:
		return 4
	case *ast.CaseClause:
		return 5
	case *ast.CommClause:
		return 6
	case *ast.DeferStmt:
		return 7
	case *ast.ForStmt:
		return 8
	case *ast.FuncDecl:
		return 9
	case *ast.GenDecl:
		return 10
	case *ast.IfStmt:
		return 11
	case *ast.IndexExpr:
		return 12
	case *ast.LabeledStmt:
		return 13
	case *ast.RangeStmt:
		return 14
	case *ast.SelectStmt:
		return 15
	case *ast.SliceExpr:
		return 16
	case *ast.StarExpr:
		return 17
	case *ast.SwitchStmt:
		return 18
	case *ast.UnaryExpr:
		return 19
	}
	return -1
}

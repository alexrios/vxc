package rules

import (
	"go/ast"
	"go/token"
	"strings"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// InefficientMapLookupRule detects loops that search a map for a single key.
type InefficientMapLookupRule struct{}

// Apply reports key scans that a direct map lookup could replace.
func (r *InefficientMapLookupRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns the AST visitor and failure collector for "inefficient-map-lookup".
func (r *InefficientMapLookupRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure

	onFailure := func(failure lint.Failure) {
		failures = append(failures, failure)
	}

	w := &lintInefficientMapLookup{
		file:      file,
		onFailure: onFailure,
	}

	return &functionBodies{visitor: w}, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "inefficient-map-lookup".
func (*InefficientMapLookupRule) Name() string {
	return "inefficient-map-lookup"
}

type lintInefficientMapLookup struct {
	file      *lint.File
	onFailure func(lint.Failure)
}

func (w *lintInefficientMapLookup) Visit(node ast.Node) ast.Visitor {

	block, ok := node.(*ast.BlockStmt)
	if !ok {
		return w
	}

	w.analyzeBlock(block)

	return w
}

func (w *lintInefficientMapLookup) analyzeBlock(b *ast.BlockStmt) {
	for _, stmt := range b.List {
		if !w.isRangeOverMapKey(stmt) {
			continue
		}

		rangeOverMap := stmt.(*ast.RangeStmt)
		key := rangeOverMap.Key.(*ast.Ident)

		if !isKeyLookup(key.Name, rangeOverMap.Body) {
			continue
		}

		w.onFailure(lint.Failure{
			Confidence: 1,
			Node:       rangeOverMap,
			Category:   lint.FailureCategoryStyle,
			Failure:    "inefficient lookup of map key",
		})
	}
}

func isKeyLookup(keyName string, blockStmt *ast.BlockStmt) bool {
	blockLen := len(blockStmt.List)
	if blockLen == 0 {
		return false
	}

	firstStmt := blockStmt.List[0]
	ifStmt, ok := firstStmt.(*ast.IfStmt)
	if !ok {
		return false
	}

	binExp, ok := ifStmt.Cond.(*ast.BinaryExpr)
	if !ok {
		return false
	}

	if !astutils.IsIdent(binExp.X, keyName) {
		return false
	}

	switch binExp.Op {
	case token.EQL:

		return blockLen == 1

	case token.NEQ:

		ifBodyStmts := ifStmt.Body.List
		if len(ifBodyStmts) < 1 {
			return false
		}

		branchStmt, ok := ifBodyStmts[0].(*ast.BranchStmt)
		if !ok || branchStmt.Tok != token.CONTINUE {
			return false
		}

		return true
	}

	return false
}

func (w *lintInefficientMapLookup) isRangeOverMapKey(stmt ast.Stmt) bool {
	rangeStmt, ok := stmt.(*ast.RangeStmt)
	if !ok {
		return false
	}

	if rangeStmt.Key == nil {
		return false
	}

	hasValueVariable := rangeStmt.Value != nil && !astutils.IsIdent(rangeStmt.Value, "_")
	if hasValueVariable {
		return false
	}

	t := w.file.Pkg.TypeOf(rangeStmt.X)
	return t != nil && strings.HasPrefix(t.String(), "map[")
}

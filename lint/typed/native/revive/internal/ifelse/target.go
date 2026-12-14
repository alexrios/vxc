package ifelse

import "go/ast"

// Target decides what line/column should be indicated by the rule in question.
type Target int

const (
	// TargetIf indicates the if statement.
	TargetIf Target = iota

	// TargetElse indicates the else branch.
	TargetElse
)

func (t Target) node(ifStmt *ast.IfStmt) ast.Node {
	switch t {
	case TargetIf:
		return ifStmt
	case TargetElse:
		return ifStmt.Else
	}
	panic("bad target")
}

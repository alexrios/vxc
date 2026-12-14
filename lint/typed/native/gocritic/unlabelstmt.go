package gocritic

import (
	"go/ast"
	"go/token"

	"golang.org/x/tools/go/ast/inspector"
)

func newUnlabelStmt(ctx *context) walker {
	c := &unlabelStmtChecker{ctx: ctx}
	return ctx.bodies(func(body inspector.Cursor) {
		checked := false
		for cur := range body.Preorder((*ast.LabeledStmt)(nil)) {
			if !checked && hasGoto(body) {
				return
			}
			checked = true
			c.visitLabel(cur)
		}
	})
}

type unlabelStmtChecker struct {
	ctx *context
}

func hasGoto(body inspector.Cursor) bool {
	for cur := range body.Preorder((*ast.BranchStmt)(nil)) {
		if cur.Node().(*ast.BranchStmt).Tok == token.GOTO {
			return true
		}
	}
	return false
}

func (c *unlabelStmtChecker) visitLabel(cur inspector.Cursor) {
	labeled := cur.Node().(*ast.LabeledStmt)
	block := c.blockStmtOf(labeled.Stmt)
	if block == nil {
		return
	}
	bodyCursor := cur.Child(labeled.Stmt).Child(block)
	name := labeled.Label.Name
	if !c.nestedUsage(bodyCursor, name) {
		c.warnRedundant(labeled)
		return
	}
	if c.isLoop(labeled.Stmt) {
		body := c.blockStmtOf(labeled.Stmt)
		if len(body.List) == 0 {
			return
		}
		last := body.List[len(body.List)-1]
		if !c.isLoop(last) {
			return
		}
		lastBody := bodyCursor.Child(last).Child(c.blockStmtOf(last))
		var found *ast.BranchStmt
		lastBody.Inspect([]ast.Node{(*ast.SelectStmt)(nil), (*ast.BranchStmt)(nil)}, func(cur inspector.Cursor) bool {
			br, ok := cur.Node().(*ast.BranchStmt)
			if ok && found == nil && br.Label != nil && br.Label.Name == name && br.Tok == token.CONTINUE {
				found = br
			}
			return false
		})
		if found != nil {
			c.warnLabeledContinue(found, name)
		}
	}
}

func (c *unlabelStmtChecker) isLoop(n ast.Node) bool {
	switch n.(type) {
	case *ast.ForStmt, *ast.RangeStmt:
		return true
	default:
		return false
	}
}

func (c *unlabelStmtChecker) blockStmtOf(n ast.Node) *ast.BlockStmt {
	switch n := n.(type) {
	case *ast.RangeStmt:
		return n.Body
	case *ast.ForStmt:
		return n.Body
	case *ast.SwitchStmt:
		return n.Body
	case *ast.TypeSwitchStmt:
		return n.Body
	case *ast.SelectStmt:
		return n.Body

	default:
		return nil
	}
}

func (c *unlabelStmtChecker) nestedUsage(body inspector.Cursor, label string) bool {
	for cur := range body.Preorder((*ast.BranchStmt)(nil)) {
		branch := cur.Node().(*ast.BranchStmt)
		if branch.Label == nil || branch.Label.Name != label || branch.Tok != token.CONTINUE && branch.Tok != token.BREAK {
			continue
		}
		for child := cur; child != body; child = child.Parent() {
			if block, ok := child.Node().(*ast.BlockStmt); ok && c.blockStmtOf(child.Parent().Node()) == block {
				return true
			}
		}
	}
	return false
}

func (c *unlabelStmtChecker) warnRedundant(cause *ast.LabeledStmt) {
	c.ctx.report(cause, "label %s is redundant", cause.Label)
}

func (c *unlabelStmtChecker) warnLabeledContinue(cause ast.Node, label string) {
	c.ctx.report(cause, "change `continue %s` to `break`", label)
}

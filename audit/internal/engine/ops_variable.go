package engine

import (
	"fmt"
	"go/ast"
)

func (c *collector) variable(id *ast.Ident) {
	if !c.cfg.Ops[VariableReplacement] || id.Name == "_" || c.cfg.Typed == nil || c.excludedVariable(id) {
		return
	}
	repl, typ, ok := c.cfg.Typed.Replacement(c.cfg.File, id)
	if !ok {
		return
	}
	start, end := c.off(id.Pos()), c.off(id.End())
	c.add(VariableReplacement, id, Site{
		Original:    id.Name,
		Replacement: repl,
		wrap: func(m int, inner string) string {
			return fmt.Sprintf("(*func() *%[1]s { if vxauditMutant() == %[2]d { return &%[3]s }; return &%[4]s }())", typ, m, repl, inner)
		},
		Real: []TextEdit{{start, end, repl}},
	})
}

func (c *collector) excludedVariable(id *ast.Ident) bool {
	switch p := c.parent().(type) {
	case *ast.IncDecStmt:
		return true
	case *ast.SelectorExpr:
		return p.Sel == id
	case *ast.KeyValueExpr:
		return p.Key == id
	case *ast.AssignStmt:
		for _, lhs := range p.Lhs {
			if lhs == id {
				return true
			}
		}
	case *ast.RangeStmt:
		return p.Key == id || p.Value == id
	case *ast.TypeAssertExpr:
		return p.Type == id
	case *ast.CallExpr:
		return p.Fun == id
	case *ast.CompositeLit:
		return p.Type == id
	case *ast.ValueSpec, *ast.Field, *ast.LabeledStmt, *ast.BranchStmt:
		return true
	}
	return false
}

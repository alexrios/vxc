package rules

import (
	"go/ast"
	"go/types"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/core"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
)

type readfile struct {
	callListRule
	pathJoin core.CallList
	clean    core.CallList

	cleanedVar map[*types.Var]ast.Node

	joinedVar map[*types.Var]ast.Node
}

func (r *readfile) isJoinFunc(n ast.Node, c *core.Context) bool {
	if call := r.pathJoin.ContainsPkgCallExpr(n, c, false); call != nil {
		for _, arg := range call.Args {
			if binExp, ok := arg.(*ast.BinaryExpr); ok {
				if _, ok := core.FindVarIdentities(binExp, c); ok {
					return true
				}
			}

			if ident, ok := arg.(*ast.Ident); ok {
				if obj := c.Info.ObjectOf(ident); obj != nil {
					if _, ok := obj.(*types.Var); ok && !core.TryResolve(ident, c) {
						return true
					}
				}
			}
		}
	}
	return false
}

func (r *readfile) isFilepathClean(v *types.Var, _ *core.Context) bool {
	_, ok := r.cleanedVar[v]
	return ok
}

func (r *readfile) trackCleanAssign(assign *ast.AssignStmt, c *core.Context) {
	if len(assign.Rhs) == 0 {
		return
	}
	if cleanCall, ok := assign.Rhs[0].(*ast.CallExpr); ok {
		if r.clean.ContainsPkgCallExpr(cleanCall, c, false) != nil {
			if len(assign.Lhs) > 0 {
				if ident, ok := assign.Lhs[0].(*ast.Ident); ok {
					if obj := c.Info.ObjectOf(ident); obj != nil {
						if v, ok := obj.(*types.Var); ok {
							r.cleanedVar[v] = cleanCall
						}
					}
				}
			}
		}
	}
}

func (r *readfile) trackJoinAssignStmt(assign *ast.AssignStmt, c *core.Context) {
	if len(assign.Rhs) == 0 {
		return
	}
	if call, ok := assign.Rhs[0].(*ast.CallExpr); ok {
		if r.pathJoin.ContainsPkgCallExpr(call, c, false) != nil {
			if len(assign.Lhs) > 0 {
				if ident, ok := assign.Lhs[0].(*ast.Ident); ok {
					if obj := c.Info.ObjectOf(ident); obj != nil {
						if v, ok := obj.(*types.Var); ok {
							r.joinedVar[v] = call
						}
					}
				}
			}
		}
	}
}

func (r *readfile) isSafeJoin(call *ast.CallExpr, c *core.Context) bool {
	if r.pathJoin.ContainsPkgCallExpr(call, c, false) == nil {
		return false
	}

	var hasBaseDir bool
	var hasCleanArg bool

	for _, arg := range call.Args {
		switch a := arg.(type) {
		case *ast.BasicLit:
			hasBaseDir = true
		case *ast.Ident:
			if core.TryResolve(a, c) {
				hasBaseDir = true
			} else if obj := c.Info.ObjectOf(a); obj != nil {
				if v, ok := obj.(*types.Var); ok && r.isFilepathClean(v, c) {
					hasCleanArg = true
				}
			}
		case *ast.CallExpr:
			if r.clean.ContainsPkgCallExpr(a, c, false) != nil {
				hasCleanArg = true
			}
		}
	}
	return hasBaseDir && hasCleanArg
}

func (r *readfile) Match(n ast.Node, c *core.Context) (*issue.Issue, error) {

	if assign, ok := n.(*ast.AssignStmt); ok {
		r.trackCleanAssign(assign, c)
		r.trackJoinAssignStmt(assign, c)
	}

	if readCall := r.calls.ContainsPkgCallExpr(n, c, false); readCall != nil {
		if len(readCall.Args) == 0 {
			return nil, core.ErrNoIssue
		}
		pathArg := readCall.Args[0]

		if cleanCall, ok := pathArg.(*ast.CallExpr); ok {
			if r.clean.ContainsPkgCallExpr(cleanCall, c, false) != nil {
				return nil, core.ErrNoIssue
			}
		}

		if joinCall, ok := pathArg.(*ast.CallExpr); ok {
			if r.isSafeJoin(joinCall, c) {
				return nil, core.ErrNoIssue
			}
			if r.isJoinFunc(joinCall, c) {
				iss := c.NewIssue(n, r.ID(), r.What, r.Severity, r.Confidence)
				return iss, nil
			}
		}

		if ident, ok := pathArg.(*ast.Ident); ok {
			if obj := c.Info.ObjectOf(ident); obj != nil {
				if v, ok := obj.(*types.Var); ok {
					if joinCall, ok := r.joinedVar[v]; ok {
						if r.isFilepathClean(v, c) {
							return nil, core.ErrNoIssue
						}
						if jc, ok := joinCall.(*ast.CallExpr); ok && r.isSafeJoin(jc, c) {
							return nil, core.ErrNoIssue
						}
						iss := c.NewIssue(n, r.ID(), r.What, r.Severity, r.Confidence)
						return iss, nil
					}
				}
			}
		}

		if binExp, ok := pathArg.(*ast.BinaryExpr); ok {
			if _, ok := core.FindVarIdentities(binExp, c); ok {
				iss := c.NewIssue(n, r.ID(), r.What, r.Severity, r.Confidence)
				return iss, nil
			}
		}

		if ident, ok := pathArg.(*ast.Ident); ok {
			if obj := c.Info.ObjectOf(ident); obj != nil {
				if v, ok := obj.(*types.Var); ok {
					if core.TryResolve(ident, c) || r.isFilepathClean(v, c) {
						return nil, core.ErrNoIssue
					}
					iss := c.NewIssue(n, r.ID(), r.What, r.Severity, r.Confidence)
					return iss, nil
				}
			}
		}
	}
	return nil, core.ErrNoIssue
}

func newReadFile(id string, _ core.Config) (core.Rule, []ast.Node) {
	rule := &readfile{
		callListRule: newCallListRule(id, "Potential file inclusion via variable", issue.Medium, issue.High),
		pathJoin:     core.NewCallList(),
		clean:        core.NewCallList(),
		cleanedVar:   make(map[*types.Var]ast.Node),
		joinedVar:    make(map[*types.Var]ast.Node),
	}
	rule.pathJoin.Add("path/filepath", "Join")
	rule.pathJoin.Add("path", "Join")
	rule.clean.Add("path/filepath", "Clean")
	rule.clean.Add("path/filepath", "Rel")
	rule.clean.Add("path/filepath", "EvalSymlinks")
	rule.Add("io/ioutil", "ReadFile")
	rule.AddAll("os", "ReadFile", "Open", "OpenFile", "Create")
	return rule, []ast.Node{(*ast.CallExpr)(nil), (*ast.AssignStmt)(nil)}
}

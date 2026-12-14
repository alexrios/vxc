package rules

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"regexp"

	"sync"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/core"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
)

type sqlStatement struct {
	issue.MetaData
	core.CallList

	patterns []*regexp.Regexp
}

var sqlCallIdents = sync.OnceValue(func() map[string]map[string]int {
	return map[string]map[string]int{
		"*database/sql.Conn": {
			"ExecContext":     1,
			"QueryContext":    1,
			"QueryRowContext": 1,
			"PrepareContext":  1,
		},
		"*database/sql.DB": {
			"Exec":            0,
			"ExecContext":     1,
			"Query":           0,
			"QueryContext":    1,
			"QueryRow":        0,
			"QueryRowContext": 1,
			"Prepare":         0,
			"PrepareContext":  1,
		},
		"*database/sql.Tx": {
			"Exec":            0,
			"ExecContext":     1,
			"Query":           0,
			"QueryContext":    1,
			"QueryRow":        0,
			"QueryRowContext": 1,
			"Prepare":         0,
			"PrepareContext":  1,
		},
	}
})

var (
	sqlRegexp = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile("(?i)(SELECT|DELETE|INSERT|UPDATE|INTO|FROM|WHERE)( |\n|\r|\t)")
	})
	sqlFormatRegexp = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile("%[^bdoxXfFp]")
	})
)

func findQueryArg(call *ast.CallExpr, ctx *core.Context) (ast.Expr, error) {
	typeName, fnName, err := core.GetCallInfo(call, ctx)
	if err != nil {
		return nil, err
	}

	if methods, ok := sqlCallIdents()[typeName]; ok {
		if i, ok := methods[fnName]; ok && i < len(call.Args) {
			return call.Args[i], nil
		}
	}

	return nil, fmt.Errorf("SQL argument index not found for %s.%s", typeName, fnName)
}

func (s *sqlStatement) MatchPatterns(str string) bool {
	for _, pattern := range s.patterns {
		if !pattern.MatchString(str) {
			return false
		}
	}
	return true
}

type sqlStrConcat struct {
	sqlStatement
}

func (s *sqlStrConcat) findInjectionInBranch(ctx *core.Context, branch []ast.Expr) *ast.BinaryExpr {
	for _, node := range branch {
		be, ok := node.(*ast.BinaryExpr)
		if !ok {
			continue
		}

		for _, op := range core.GetBinaryExprOperands(be) {
			if core.TryResolve(op, ctx) {
				continue
			}
			return be
		}
	}
	return nil
}

func (s *sqlStrConcat) checkQuery(call *ast.CallExpr, ctx *core.Context) (*issue.Issue, error) {
	query, err := findQueryArg(call, ctx)
	if err != nil {
		return nil, err
	}

	if be, ok := query.(*ast.BinaryExpr); ok {
		operands := core.GetBinaryExprOperands(be)
		if start, ok := operands[0].(*ast.BasicLit); ok {
			if str, e := core.GetString(start); e == nil && s.MatchPatterns(str) {
				for _, op := range operands[1:] {
					if core.TryResolve(op, ctx) {
						continue
					}
					return ctx.NewIssue(be, s.ID(), s.What, s.Severity, s.Confidence), nil
				}
			}
		}
		return nil, core.ErrNoIssue
	}

	ident, ok := query.(*ast.Ident)
	if !ok {
		return nil, core.ErrNoIssue
	}

	v, ok := ctx.Info.ObjectOf(ident).(*types.Var)
	if !ok {
		return nil, core.ErrNoIssue
	}

	isPkgLevel := ctx.Pkg != nil && v.Parent() == ctx.Pkg.Scope()

	var filesToSearch []*ast.File
	if isPkgLevel {
		filesToSearch = ctx.PkgFiles
	} else {
		callFile := core.ContainingFile(call, ctx)
		if callFile == nil {
			return nil, core.ErrNoIssue
		}
		filesToSearch = []*ast.File{callFile}
	}

	declRHS := []ast.Expr{}
	foundDecl := false

	var declFile *ast.File
	if ctx.FileSet != nil {
		if posFile := ctx.FileSet.File(v.Pos()); posFile != nil {
			targetName := posFile.Name()
			for _, f := range filesToSearch {
				if fileInfo := ctx.FileSet.File(f.Pos()); fileInfo != nil && fileInfo.Name() == targetName {
					declFile = f
					break
				}
			}
		}
	}

	if declFile != nil {
		ast.Inspect(declFile, func(n ast.Node) bool {
			switch d := n.(type) {
			case *ast.ValueSpec:
				for _, name := range d.Names {
					if name.Pos() == v.Pos() && ctx.Info.ObjectOf(name) == v {
						declRHS = d.Values
						foundDecl = true
						return false
					}
				}
			case *ast.AssignStmt:
				if d.Tok == token.DEFINE {
					for _, lhs := range d.Lhs {
						if id, ok := lhs.(*ast.Ident); ok && id.Pos() == v.Pos() && ctx.Info.ObjectOf(id) == v {
							declRHS = d.Rhs
							foundDecl = true
							return false
						}
					}
				}
			}
			return true
		})
	}

	if foundDecl {

		hasSQLPattern := false
		for _, val := range declRHS {
			if str, err := core.GetStringRecursive(val); err == nil && s.MatchPatterns(str) {
				hasSQLPattern = true
				break
			}
		}

		if inj := s.findInjectionInBranch(ctx, declRHS); inj != nil {
			return ctx.NewIssue(inj, s.ID(), s.What, s.Severity, s.Confidence), nil
		}

		if !hasSQLPattern {
			return nil, core.ErrNoIssue
		}
	} else {

		return nil, core.ErrNoIssue
	}

	for _, f := range filesToSearch {
		var found *ast.AssignStmt
		ast.Inspect(f, func(n ast.Node) bool {
			assign, ok := n.(*ast.AssignStmt)
			if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
				return true
			}
			lIdent, ok := assign.Lhs[0].(*ast.Ident)
			if !ok || ctx.Info.ObjectOf(lIdent) != v {
				return true
			}

			var appended ast.Expr
			switch assign.Tok {
			case token.ADD_ASSIGN:
				appended = assign.Rhs[0]
			case token.ASSIGN:
				be, ok := assign.Rhs[0].(*ast.BinaryExpr)
				if !ok || be.Op != token.ADD {
					return true
				}
				left, ok := be.X.(*ast.Ident)
				if !ok || ctx.Info.ObjectOf(left) != v {
					return true
				}
				appended = be.Y
			default:
				return true
			}

			if !core.TryResolve(appended, ctx) {
				found = assign
				return false
			}
			return true
		})
		if found != nil {
			return ctx.NewIssue(found, s.ID(), s.What, s.Severity, s.Confidence), nil
		}
	}

	return nil, core.ErrNoIssue
}

func (s *sqlStrConcat) Match(n ast.Node, ctx *core.Context) (*issue.Issue, error) {
	switch stmt := n.(type) {
	case *ast.AssignStmt:
		for _, expr := range stmt.Rhs {
			if call, ok := expr.(*ast.CallExpr); ok && s.ContainsCallExpr(expr, ctx) != nil {
				return s.checkQuery(call, ctx)
			}
		}
	case *ast.ExprStmt:
		if call, ok := stmt.X.(*ast.CallExpr); ok && s.ContainsCallExpr(call, ctx) != nil {
			return s.checkQuery(call, ctx)
		}
	}
	return nil, core.ErrNoIssue
}

func newSQLStrConcat(id string, _ core.Config) (core.Rule, []ast.Node) {
	rule := &sqlStrConcat{
		sqlStatement: sqlStatement{
			patterns: []*regexp.Regexp{sqlRegexp()},
			MetaData: issue.NewMetaData(id, "SQL string concatenation", issue.Medium, issue.High),
			CallList: core.NewCallList(),
		},
	}

	for typ, methods := range sqlCallIdents() {
		for method := range methods {
			rule.Add(typ, method)
		}
	}
	return rule, []ast.Node{(*ast.AssignStmt)(nil), (*ast.ExprStmt)(nil)}
}

type sqlStrFormat struct {
	core.CallList
	sqlStatement
	fmtCalls      core.CallList
	noIssue       core.CallList
	noIssueQuoted core.CallList
}

func (s *sqlStrFormat) checkQuery(call *ast.CallExpr, ctx *core.Context) (*issue.Issue, error) {
	query, err := findQueryArg(call, ctx)
	if err != nil {
		return nil, err
	}

	ident, ok := query.(*ast.Ident)
	if !ok {
		return nil, core.ErrNoIssue
	}

	v, ok := ctx.Info.ObjectOf(ident).(*types.Var)
	if !ok {
		return nil, core.ErrNoIssue
	}

	callFile := core.ContainingFile(call, ctx)
	if callFile == nil {
		return nil, core.ErrNoIssue
	}

	var foundIssue *issue.Issue
	ast.Inspect(callFile, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok || assign.Tok != token.DEFINE {
			return true
		}

		for _, lhs := range assign.Lhs {
			if defIdent, ok := lhs.(*ast.Ident); ok &&
				defIdent.Pos() == v.Pos() && ctx.Info.ObjectOf(defIdent) == v {

				for _, expr := range assign.Rhs {
					if expr == nil {
						continue
					}
					if iss := s.checkFormatting(expr, ctx); iss != nil {
						foundIssue = iss
						return false
					}
				}
				return false
			}
		}
		return true
	})

	return foundIssue, nil
}

func (s *sqlStrFormat) checkFormatting(n ast.Node, ctx *core.Context) *issue.Issue {

	argIndex := 0
	if node := s.fmtCalls.ContainsPkgCallExpr(n, ctx, false); node != nil {

		if sel, ok := node.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Fprintf" {

			if arg, ok := node.Args[0].(*ast.SelectorExpr); ok {
				if ident, ok := arg.X.(*ast.Ident); ok && s.noIssue.Contains(ident.Name, arg.Sel.Name) {
					return nil
				}
			}

			argIndex = 1
		}

		if len(node.Args) == 0 {
			return nil
		}

		formatter, ok := core.ConcatString(node.Args[argIndex], ctx)
		if !ok || formatter == "" {
			return nil
		}

		if argIndex+1 < len(node.Args) {
			allSafe := true
			for _, arg := range node.Args[argIndex+1:] {
				if s.noIssueQuoted.ContainsPkgCallExpr(arg, ctx, true) == nil && !core.TryResolve(arg, ctx) {
					allSafe = false
					break
				}
			}
			if allSafe {
				return nil
			}
		}

		if s.MatchPatterns(formatter) {
			return ctx.NewIssue(n, s.ID(), s.What, s.Severity, s.Confidence)
		}
	}
	return nil
}

func (s *sqlStrFormat) Match(n ast.Node, ctx *core.Context) (*issue.Issue, error) {
	switch stmt := n.(type) {
	case *ast.AssignStmt:
		for _, expr := range stmt.Rhs {
			if call, ok := expr.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
					if sqlCall, ok := sel.X.(*ast.CallExpr); ok && s.ContainsCallExpr(sqlCall, ctx) != nil {
						return s.checkQuery(sqlCall, ctx)
					}
				}
				if s.ContainsCallExpr(expr, ctx) != nil {
					return s.checkQuery(call, ctx)
				}
			}
		}
	case *ast.ExprStmt:
		if call, ok := stmt.X.(*ast.CallExpr); ok && s.ContainsCallExpr(call, ctx) != nil {
			return s.checkQuery(call, ctx)
		}
	}
	return nil, core.ErrNoIssue
}

func newSQLStrFormat(id string, _ core.Config) (core.Rule, []ast.Node) {
	rule := &sqlStrFormat{
		CallList:      core.NewCallList(),
		fmtCalls:      core.NewCallList(),
		noIssue:       core.NewCallList(),
		noIssueQuoted: core.NewCallList(),
		sqlStatement: sqlStatement{
			patterns: []*regexp.Regexp{sqlRegexp(), sqlFormatRegexp()},
			MetaData: issue.NewMetaData(id, "SQL string formatting", issue.Medium, issue.High),
		},
	}
	for typ, methods := range sqlCallIdents() {
		for method := range methods {
			rule.Add(typ, method)
		}
	}
	rule.fmtCalls.AddAll("fmt", "Sprint", "Sprintf", "Sprintln", "Fprintf")
	rule.noIssue.AddAll("os", "Stdout", "Stderr")
	rule.noIssueQuoted.Add("github.com/lib/pq", "QuoteIdentifier")
	return rule, []ast.Node{(*ast.AssignStmt)(nil), (*ast.ExprStmt)(nil)}
}

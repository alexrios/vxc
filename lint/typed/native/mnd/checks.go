package mnd

import (
	"go/ast"
	"go/token"
	"strconv"
	"sync"

	"golang.org/x/tools/go/analysis"
)

const (
	argumentCheck  = "argument"
	caseCheck      = "case"
	conditionCheck = "condition"
	operationCheck = "operation"
	returnCheck    = "return"
	assignCheck    = "assign"
	reportMsg      = "Magic number: %v, in <%s> detected"
)

var (
	constantDefinitions = map[string]bool{}
	constantsMu         sync.RWMutex
)

type argumentAnalyzer struct {
	config *config
	pass   *analysis.Pass
}

func newArgumentAnalyzer(pass *analysis.Pass, c *config) *argumentAnalyzer {
	return &argumentAnalyzer{pass: pass, config: c}
}

func (a *argumentAnalyzer) nodeFilter() []ast.Node {
	return []ast.Node{
		(*ast.GenDecl)(nil),
		(*ast.CallExpr)(nil),
	}
}

func (a *argumentAnalyzer) check(n ast.Node) {
	switch expr := n.(type) {
	case *ast.CallExpr:
		a.checkCallExpr(expr)
	case *ast.GenDecl:
		if expr.Tok != token.CONST {
			return
		}
		for _, x := range expr.Specs {
			pos := a.pass.Fset.Position(x.Pos())
			constantsMu.Lock()
			constantDefinitions[pos.Filename+":"+strconv.Itoa(pos.Line)] = true
			constantsMu.Unlock()
		}
	}
}

func (a *argumentAnalyzer) checkCallExpr(expr *ast.CallExpr) {
	pos := a.pass.Fset.Position(expr.Pos())
	constantsMu.RLock()
	ok := constantDefinitions[pos.Filename+":"+strconv.Itoa(pos.Line)]
	constantsMu.RUnlock()
	if ok {
		return
	}

	switch f := expr.Fun.(type) {
	case *ast.SelectorExpr:
		switch prefix := f.X.(type) {
		case *ast.Ident:
			if a.config.isIgnoredFunction(prefix.Name + "." + f.Sel.Name) {
				return
			}
		}
	case *ast.Ident:
		if a.config.isIgnoredFunction(f.Name) {
			return
		}
	}

	for i, arg := range expr.Args {
		switch x := arg.(type) {
		case *ast.BasicLit:
			if !a.isMagicNumber(x) {
				continue
			}
			if i == 0 {
				a.pass.Reportf(x.Pos(), reportMsg, x.Value, argumentCheck)
			} else {
				switch expr.Args[i].(type) {
				case *ast.BasicLit:
					if a.isMagicNumber(x) {
						a.pass.Reportf(x.Pos(), reportMsg, x.Value, argumentCheck)
					}
				}
			}
		case *ast.BinaryExpr:
			a.checkBinaryExpr(x)
		}
	}
}

func (a *argumentAnalyzer) checkBinaryExpr(expr *ast.BinaryExpr) {
	switch x := expr.X.(type) {
	case *ast.BasicLit:
		if a.isMagicNumber(x) {
			a.pass.Reportf(x.Pos(), reportMsg, x.Value, argumentCheck)
		}
	}
	switch y := expr.Y.(type) {
	case *ast.BasicLit:
		if a.isMagicNumber(y) {
			a.pass.Reportf(y.Pos(), reportMsg, y.Value, argumentCheck)
		}
	}
}

func (a *argumentAnalyzer) isMagicNumber(l *ast.BasicLit) bool {
	return (l.Kind == token.FLOAT || l.Kind == token.INT) && !a.config.isIgnoredNumber(l.Value)
}

type assignAnalyzer struct {
	pass   *analysis.Pass
	config *config
}

func newAssignAnalyzer(pass *analysis.Pass, c *config) *assignAnalyzer {
	return &assignAnalyzer{pass: pass, config: c}
}

func (a *assignAnalyzer) nodeFilter() []ast.Node {
	return []ast.Node{
		(*ast.KeyValueExpr)(nil),
		(*ast.AssignStmt)(nil),
	}
}

func (a *assignAnalyzer) check(n ast.Node) {
	switch expr := n.(type) {
	case *ast.KeyValueExpr:
		switch x := expr.Value.(type) {
		case *ast.BasicLit:
			if a.isMagicNumber(x) {
				a.pass.Reportf(x.Pos(), reportMsg, x.Value, assignCheck)
			}
		case *ast.BinaryExpr:
			a.checkBinaryExpr(x)
		}
	case *ast.AssignStmt:
		for _, e := range expr.Rhs {
			switch y := e.(type) {
			case *ast.UnaryExpr:
				a.checkUnaryExpr(y)
			case *ast.BinaryExpr:
				switch x := y.Y.(type) {
				case *ast.UnaryExpr:
					a.checkUnaryExpr(x)
				}
			}
		}
	}
}

func (a *assignAnalyzer) checkUnaryExpr(expr *ast.UnaryExpr) {
	switch x := expr.X.(type) {
	case *ast.BasicLit:
		if a.isMagicNumber(x) {
			a.pass.Reportf(x.Pos(), reportMsg, x.Value, assignCheck)
		}
	}
}

func (a *assignAnalyzer) checkBinaryExpr(expr *ast.BinaryExpr) {
	switch x := expr.X.(type) {
	case *ast.BasicLit:
		if a.isMagicNumber(x) {
			a.pass.Reportf(x.Pos(), reportMsg, x.Value, assignCheck)
		}
	}
	switch y := expr.Y.(type) {
	case *ast.BasicLit:
		if a.isMagicNumber(y) {
			a.pass.Reportf(y.Pos(), reportMsg, y.Value, assignCheck)
		}
	}
}

func (a *assignAnalyzer) isMagicNumber(l *ast.BasicLit) bool {
	return (l.Kind == token.FLOAT || l.Kind == token.INT) && !a.config.isIgnoredNumber(l.Value)
}

type caseAnalyzer struct {
	pass   *analysis.Pass
	config *config
}

func newCaseAnalyzer(pass *analysis.Pass, c *config) *caseAnalyzer {
	return &caseAnalyzer{pass: pass, config: c}
}

func (a *caseAnalyzer) nodeFilter() []ast.Node {
	return []ast.Node{
		(*ast.CaseClause)(nil),
	}
}

func (a *caseAnalyzer) check(n ast.Node) {
	caseClause, ok := n.(*ast.CaseClause)
	if !ok {
		return
	}
	for _, c := range caseClause.List {
		switch x := c.(type) {
		case *ast.BasicLit:
			if a.isMagicNumber(x) {
				a.pass.Reportf(x.Pos(), reportMsg, x.Value, caseCheck)
			}
		case *ast.BinaryExpr:
			a.checkBinaryExpr(x)
		}
	}
}

func (a *caseAnalyzer) checkBinaryExpr(expr *ast.BinaryExpr) {
	switch x := expr.X.(type) {
	case *ast.BasicLit:
		if a.isMagicNumber(x) {
			a.pass.Reportf(x.Pos(), reportMsg, x.Value, caseCheck)
		}
	}
	switch y := expr.Y.(type) {
	case *ast.BasicLit:
		if a.isMagicNumber(y) {
			a.pass.Reportf(y.Pos(), reportMsg, y.Value, caseCheck)
		}
	}
}

func (a *caseAnalyzer) isMagicNumber(l *ast.BasicLit) bool {
	return (l.Kind == token.FLOAT || l.Kind == token.INT) && !a.config.isIgnoredNumber(l.Value)
}

type conditionAnalyzer struct {
	pass   *analysis.Pass
	config *config
}

func newConditionAnalyzer(pass *analysis.Pass, c *config) *conditionAnalyzer {
	return &conditionAnalyzer{pass: pass, config: c}
}

func (a *conditionAnalyzer) nodeFilter() []ast.Node {
	return []ast.Node{
		(*ast.IfStmt)(nil),
	}
}

func (a *conditionAnalyzer) check(n ast.Node) {
	expr, ok := n.(*ast.IfStmt).Cond.(*ast.BinaryExpr)
	if !ok {
		return
	}
	switch x := expr.X.(type) {
	case *ast.BasicLit:
		if a.isMagicNumber(x) {
			a.pass.Reportf(x.Pos(), reportMsg, x.Value, conditionCheck)
		}
	}
	switch y := expr.Y.(type) {
	case *ast.BasicLit:
		if a.isMagicNumber(y) {
			a.pass.Reportf(y.Pos(), reportMsg, y.Value, conditionCheck)
		}
	}
}

func (a *conditionAnalyzer) isMagicNumber(l *ast.BasicLit) bool {
	return (l.Kind == token.FLOAT || l.Kind == token.INT) && !a.config.isIgnoredNumber(l.Value)
}

type operationAnalyzer struct {
	pass   *analysis.Pass
	config *config
}

func newOperationAnalyzer(pass *analysis.Pass, c *config) *operationAnalyzer {
	return &operationAnalyzer{pass: pass, config: c}
}

func (a *operationAnalyzer) nodeFilter() []ast.Node {
	return []ast.Node{
		(*ast.AssignStmt)(nil),
		(*ast.ParenExpr)(nil),
	}
}

func (a *operationAnalyzer) check(n ast.Node) {
	switch expr := n.(type) {
	case *ast.ParenExpr:
		switch x := expr.X.(type) {
		case *ast.BinaryExpr:
			a.checkBinaryExpr(x)
		}
	case *ast.AssignStmt:
		for _, y := range expr.Rhs {
			switch x := y.(type) {
			case *ast.BinaryExpr:
				switch xExpr := x.X.(type) {
				case *ast.BinaryExpr:
					a.checkBinaryExpr(xExpr)
				}
				switch yExpr := x.Y.(type) {
				case *ast.BinaryExpr:
					a.checkBinaryExpr(yExpr)
				}
				a.checkBinaryExpr(x)
			}
		}
	}
}

func (a *operationAnalyzer) checkBinaryExpr(expr *ast.BinaryExpr) {
	switch x := expr.X.(type) {
	case *ast.BasicLit:
		if a.isMagicNumber(x) {
			a.pass.Reportf(x.Pos(), reportMsg, x.Value, operationCheck)
		}
	}
	switch y := expr.Y.(type) {
	case *ast.BasicLit:
		if a.isMagicNumber(y) {
			a.pass.Reportf(y.Pos(), reportMsg, y.Value, operationCheck)
		}
	}
}

func (a *operationAnalyzer) isMagicNumber(l *ast.BasicLit) bool {
	return (l.Kind == token.FLOAT || l.Kind == token.INT) && !a.config.isIgnoredNumber(l.Value)
}

type returnAnalyzer struct {
	pass   *analysis.Pass
	config *config
}

func newReturnAnalyzer(pass *analysis.Pass, c *config) *returnAnalyzer {
	return &returnAnalyzer{pass: pass, config: c}
}

func (a *returnAnalyzer) nodeFilter() []ast.Node {
	return []ast.Node{
		(*ast.ReturnStmt)(nil),
	}
}

func (a *returnAnalyzer) check(n ast.Node) {
	stmt, ok := n.(*ast.ReturnStmt)
	if !ok {
		return
	}
	for _, expr := range stmt.Results {
		switch x := expr.(type) {
		case *ast.BasicLit:
			if a.isMagicNumber(x) {
				a.pass.Reportf(x.Pos(), reportMsg, x.Value, returnCheck)
			}
		case *ast.BinaryExpr:
			a.checkBinaryExpr(x)
		}
	}
}

func (a *returnAnalyzer) checkBinaryExpr(expr *ast.BinaryExpr) {
	switch x := expr.X.(type) {
	case *ast.BasicLit:
		if a.isMagicNumber(x) {
			a.pass.Reportf(x.Pos(), reportMsg, x.Value, returnCheck)
		}
	}
	switch y := expr.Y.(type) {
	case *ast.BasicLit:
		if a.isMagicNumber(y) {
			a.pass.Reportf(y.Pos(), reportMsg, y.Value, returnCheck)
		}
	}
}

func (a *returnAnalyzer) isMagicNumber(l *ast.BasicLit) bool {
	return (l.Kind == token.FLOAT || l.Kind == token.INT) && !a.config.isIgnoredNumber(l.Value)
}

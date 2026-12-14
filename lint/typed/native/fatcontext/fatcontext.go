// Package fatcontext is vxc's own port of the fatcontext analyzer of go.augendre.info/fatcontext (MIT), with the same findings, messages and suggested fixes as the hosted one.
// It reports a context stored in a loop, a function literal or a struct pointer that nests a context inside its own scope.
package fatcontext

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/printer"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer is fatcontext with golangci-lint's default settings.
var Analyzer, _ = newAnalyzer(typedapi.FatcontextSettings{})

// Configure builds the analyzer from the linters.settings.fatcontext entry of the configuration.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.FatcontextSettings]("fatcontext", m)
	if err != nil {
		return nil, err
	}
	return newAnalyzer(s)
}

type config struct {
	detectInStructPointers bool
	checkLoops             bool
	checkFunctionLiterals  bool
}

var (
	errUnknown         = errors.New("unknown node type")
	errInvalidAnalysis = errors.New("invalid analysis")
)

const (
	categoryInLoop          = "nested context in loop"
	categoryInFuncLit       = "nested context in function literal"
	categoryInStructPointer = "potential nested context in struct pointer"
	categoryUnsupported     = "unsupported nested context type"
)

func newAnalyzer(s typedapi.FatcontextSettings) (*analysis.Analyzer, error) {
	c := config{
		detectInStructPointers: s.CheckStructPointers,
		checkLoops:             orDefault(s.CheckLoops, true),
		checkFunctionLiterals:  orDefault(s.CheckFunctionLiterals, true),
	}
	return &analysis.Analyzer{
		Name:     "fatcontext",
		Doc:      "detects nested contexts in loops and function literals",
		Run:      func(pass *analysis.Pass) (any, error) { return run(pass, c) },
		Requires: []*analysis.Analyzer{inspect.Analyzer},
	}, nil
}

func orDefault(b *bool, def bool) bool {
	if b == nil {
		return def
	}
	return *b
}

func run(pass *analysis.Pass, c config) (any, error) {
	inspctr, typeValid := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	if !typeValid {
		return nil, errInvalidAnalysis
	}
	nodeFilter := []ast.Node{
		(*ast.ForStmt)(nil),
		(*ast.RangeStmt)(nil),
		(*ast.FuncLit)(nil),
		(*ast.FuncDecl)(nil),
	}
	inspctr.WithStack(nodeFilter, func(node ast.Node, push bool, stack []ast.Node) bool {
		if push {
			check(pass, c, node, stack)
		}
		return true
	})
	return nil, nil
}

func check(pass *analysis.Pass, c config, node ast.Node, stack []ast.Node) {
	if funcLit, typeValid := node.(*ast.FuncLit); typeValid && isRunOnce(pass, funcLit, stack) {
		return
	}
	body, err := getBody(node)
	if err != nil || body == nil {
		return
	}
	assignStmt := findNestedContext(pass, node, body.List)
	if assignStmt == nil {
		return
	}
	category := getCategory(pass, node, assignStmt)
	if c.shouldIgnoreReport(category) {
		return
	}
	pass.Report(analysis.Diagnostic{
		Pos:            assignStmt.Pos(),
		Message:        category,
		SuggestedFixes: getSuggestedFixes(pass, assignStmt, category),
	})
}

func (c config) shouldIgnoreReport(category string) bool {
	switch category {
	case categoryInLoop:
		return !c.checkLoops
	case categoryInFuncLit:
		return !c.checkFunctionLiterals
	case categoryInStructPointer:
		return !c.detectInStructPointers
	}
	return false
}

func isRunOnce(pass *analysis.Pass, funcLit *ast.FuncLit, stack []ast.Node) bool {
	if len(stack) < 2 {
		return false
	}
	call, typeValid := stack[len(stack)-2].(*ast.CallExpr)
	if !typeValid {
		return false
	}
	var runOnce bool
	if call.Fun == ast.Expr(funcLit) {
		if len(stack) < 3 {
			return false
		}
		_, runOnce = stack[len(stack)-3].(*ast.DeferStmt)
	} else {
		runOnce = isCleanupCall(pass, call)
	}
	if !runOnce {
		return false
	}
	for _, ancestor := range stack {
		switch ancestor.(type) {
		case *ast.ForStmt, *ast.RangeStmt:
			return false
		}
	}
	return true
}

func isCleanupCall(pass *analysis.Pass, call *ast.CallExpr) bool {
	selector, typeValid := call.Fun.(*ast.SelectorExpr)
	if !typeValid || selector.Sel.Name != "Cleanup" {
		return false
	}
	typ := pass.TypesInfo.TypeOf(selector.X)
	if ptr, isPtr := typ.(*types.Pointer); isPtr {
		typ = ptr.Elem()
	}
	named, typeValid := typ.(*types.Named)
	if !typeValid {
		return false
	}
	obj := named.Obj()
	if obj == nil || obj.Pkg() == nil || obj.Pkg().Path() != "testing" {
		return false
	}
	switch obj.Name() {
	case "T", "B", "TB":
		return true
	}
	return false
}

func getSuggestedFixes(pass *analysis.Pass, assignStmt *ast.AssignStmt, category string) []analysis.SuggestedFix {
	switch category {
	case categoryInStructPointer, categoryUnsupported:
		return nil
	}
	suggestedStmt := ast.AssignStmt{
		Lhs:    assignStmt.Lhs,
		TokPos: assignStmt.TokPos,
		Tok:    token.DEFINE,
		Rhs:    assignStmt.Rhs,
	}
	suggested, err := render(pass.Fset, &suggestedStmt)
	var fixes []analysis.SuggestedFix
	if err == nil {
		fixes = append(fixes, analysis.SuggestedFix{
			Message: "replace `=` with `:=`",
			TextEdits: []analysis.TextEdit{{
				Pos:     assignStmt.Pos(),
				End:     assignStmt.End(),
				NewText: suggested,
			}},
		})
	}
	return fixes
}

func getCategory(pass *analysis.Pass, node ast.Node, assignStmt *ast.AssignStmt) string {
	switch node.(type) {
	case *ast.ForStmt, *ast.RangeStmt:
		return categoryInLoop
	}
	if isPointer(pass, assignStmt.Lhs[0]) {
		return categoryInStructPointer
	}
	switch node.(type) {
	case *ast.FuncLit, *ast.FuncDecl:
		return categoryInFuncLit
	default:
		return categoryUnsupported
	}
}

func getBody(node ast.Node) (*ast.BlockStmt, error) {
	switch typedNode := node.(type) {
	case *ast.ForStmt:
		return typedNode.Body, nil
	case *ast.RangeStmt:
		return typedNode.Body, nil
	case *ast.FuncLit:
		return typedNode.Body, nil
	case *ast.FuncDecl:
		return typedNode.Body, nil
	}
	return nil, errUnknown
}

func findNestedContext(pass *analysis.Pass, node ast.Node, stmts []ast.Stmt) *ast.AssignStmt {
	resetContexts := make(map[string]bool)
	for _, stmt := range stmts {
		if found := findNestedContext(pass, node, getStmtList(stmt)); found != nil {
			return found
		}
		assignStmt, ok := stmt.(*ast.AssignStmt)
		if !ok {
			continue
		}
		t := pass.TypesInfo.TypeOf(assignStmt.Lhs[0])
		if t == nil {
			continue
		}
		if t.String() != "context.Context" {
			continue
		}
		if assignStmt.Tok == token.DEFINE {
			continue
		}
		varName := getVarName(pass, assignStmt)
		if isEmptyContext(assignStmt.Rhs[0]) {
			if varName != "" {
				resetContexts[varName] = true
			}
			continue
		}
		if varName != "" && resetContexts[varName] {
			continue
		}
		if isPointer(pass, assignStmt.Lhs[0]) {
			return assignStmt
		}
		if isWithinLoop(assignStmt.Lhs[0], node, pass) {
			continue
		}
		return assignStmt
	}
	return nil
}

func getVarName(pass *analysis.Pass, assignStmt *ast.AssignStmt) string {
	varName := ""
	if ident, ok := assignStmt.Lhs[0].(*ast.Ident); ok {
		varName = ident.Name
	} else if sel, ok := assignStmt.Lhs[0].(*ast.SelectorExpr); ok {
		if rendered, err := render(pass.Fset, sel); err == nil {
			varName = string(rendered)
		}
	}
	return varName
}

func getStmtList(stmt ast.Stmt) []ast.Stmt {
	switch typedStmt := stmt.(type) {
	case *ast.BlockStmt:
		return typedStmt.List
	case *ast.IfStmt:
		return typedStmt.Body.List
	case *ast.SwitchStmt:
		return typedStmt.Body.List
	case *ast.CaseClause:
		return typedStmt.Body
	case *ast.SelectStmt:
		return typedStmt.Body.List
	case *ast.CommClause:
		return typedStmt.Body
	}
	return nil
}

func render(fset *token.FileSet, x any) ([]byte, error) {
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, fset, x); err != nil {
		return nil, fmt.Errorf("printing node: %w", err)
	}
	return buf.Bytes(), nil
}

func isEmptyContext(exp ast.Expr) bool {
	call, typeValid := exp.(*ast.CallExpr)
	if !typeValid {
		return false
	}
	selector, typeValid := call.Fun.(*ast.SelectorExpr)
	if !typeValid {
		return false
	}
	ident, typeValid := selector.X.(*ast.Ident)
	if !typeValid {
		return false
	}
	isContextPackage := ident.Name == "context"
	isSafeFunc := selector.Sel.Name == "Background" || selector.Sel.Name == "TODO"
	if isContextPackage && isSafeFunc {
		return true
	}
	if selector.Sel.Name != "Context" {
		return false
	}
	if ident.Obj == nil || ident.Obj.Decl == nil {
		return false
	}
	decl, typeValid := ident.Obj.Decl.(*ast.Field)
	if !typeValid {
		return false
	}
	var declType any = decl.Type
	if star, typeValid := decl.Type.(*ast.StarExpr); typeValid {
		declType = star.X
	}
	declSelector, typeValid := declType.(*ast.SelectorExpr)
	if !typeValid {
		return false
	}
	declIdent, typeValid := declSelector.X.(*ast.Ident)
	if !typeValid {
		return false
	}
	isTestingPackage := declIdent.Name == "testing"
	isValidType := declSelector.Sel.Name == "T" || declSelector.Sel.Name == "B" || declSelector.Sel.Name == "TB"
	isSafeFunc = selector.Sel.Name == "Context"
	return isTestingPackage && isValidType && isSafeFunc
}

func isWithinLoop(exp ast.Expr, node ast.Node, pass *analysis.Pass) bool {
	lhs := getRootIdent(pass, exp)
	if lhs == nil {
		return false
	}
	obj := pass.TypesInfo.ObjectOf(lhs)
	if obj == nil {
		return false
	}
	scope := obj.Parent()
	if scope == nil {
		return false
	}
	return scope.Pos() >= node.Pos() && scope.End() <= node.End()
}

func getRootIdent(pass *analysis.Pass, node ast.Node) *ast.Ident {
	for {
		switch typedNode := node.(type) {
		case *ast.Ident:
			return typedNode
		case *ast.IndexExpr:
			node = typedNode.X
		case *ast.SelectorExpr:
			if sel, ok := pass.TypesInfo.Selections[typedNode]; ok && sel.Indirect() {
				return nil
			}
			node = typedNode.X
		default:
			return nil
		}
	}
}

func isPointer(pass *analysis.Pass, exp ast.Node) bool {
	if n, ok := exp.(*ast.SelectorExpr); ok {
		sel, ok := pass.TypesInfo.Selections[n]
		return ok && sel.Indirect()
	}
	return false
}

// Package exhaustruct is vxc's own port of the exhaustruct analyzer of dev.gaijin.team/go/exhaustruct/v4 (MIT), with the same findings and messages as the hosted one.
// It reports the composite literals of structs that leave a field out, unless the field is tagged `exhaustruct:"optional"`.
package exhaustruct

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"strings"
	"sync"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer is exhaustruct with golangci-lint's default settings.
var Analyzer, _ = newAnalyzer(typedapi.ExhaustructSettings{})

// Configure builds the analyzer from the linters.settings.exhaustruct entry of the configuration.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.ExhaustructSettings]("exhaustruct", m)
	if err != nil {
		return nil, err
	}
	return newAnalyzer(s)
}

type config struct {
	includePatterns        patternList
	excludePatterns        patternList
	allowEmpty             bool
	allowEmptyPatterns     patternList
	allowEmptyReturns      bool
	allowEmptyDeclarations bool
}

type analyzer struct {
	config config

	structFields fieldsCache
	comments     commentCache

	typeProcessingNeed   map[string]bool
	typeProcessingNeedMu sync.RWMutex
}

func newAnalyzer(s typedapi.ExhaustructSettings) (*analysis.Analyzer, error) {
	inc, err := newPatternList(s.Include)
	if err != nil {
		return nil, fmt.Errorf("compile include patterns: %w", err)
	}
	exc, err := newPatternList(s.Exclude)
	if err != nil {
		return nil, fmt.Errorf("compile exclude patterns: %w", err)
	}
	allow, err := newPatternList(s.AllowEmptyRx)
	if err != nil {
		return nil, fmt.Errorf("compile allow empty patterns: %w", err)
	}
	a := &analyzer{
		config: config{
			includePatterns:        inc,
			excludePatterns:        exc,
			allowEmpty:             s.AllowEmpty,
			allowEmptyPatterns:     allow,
			allowEmptyReturns:      s.AllowEmptyReturns,
			allowEmptyDeclarations: s.AllowEmptyDeclarations,
		},
		typeProcessingNeed: make(map[string]bool),
	}
	return &analysis.Analyzer{
		Name:     "exhaustruct",
		Doc:      "Checks if all structure fields are initialized",
		Run:      a.run,
		Requires: []*analysis.Analyzer{inspect.Analyzer},
	}, nil
}

func (a *analyzer) run(pass *analysis.Pass) (any, error) {
	insp := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	insp.WithStack([]ast.Node{(*ast.CompositeLit)(nil)}, a.newVisitor(pass))
	return nil, nil
}

func (a *analyzer) newVisitor(pass *analysis.Pass) func(n ast.Node, push bool, stack []ast.Node) bool {
	return func(n ast.Node, push bool, stack []ast.Node) bool {
		if !push {
			return true
		}
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		structTyp, typeInfo, ok := getStructType(pass, lit)
		if !ok {
			return true
		}
		if len(lit.Elts) == 0 && a.checkEmptyStructAllowed(pass, stack, typeInfo) {
			return true
		}
		file := a.comments.get(pass.Fset, stack[0].(*ast.File))
		rc := getCompositeLitRelatedComments(stack, file)
		pos, msg := a.processStruct(pass, lit, structTyp, typeInfo, rc)
		if pos != nil {
			pass.Reportf(*pos, "%s", msg)
		}
		return true
	}
}

func (a *analyzer) checkEmptyStructAllowed(pass *analysis.Pass, stack []ast.Node, typeInfo *typeInfo) bool {
	if a.config.allowEmpty {
		return true
	}
	if a.config.allowEmptyPatterns.matchFullString(typeInfo.String()) {
		return true
	}
	if ret, ok := getParentReturnStmt(stack); ok {
		if a.config.allowEmptyReturns {
			return true
		}
		if isErrorReturnStatement(pass, ret, stack[len(stack)-1]) {
			return true
		}
	}
	if isChildOfVariableDeclaration(stack) && a.config.allowEmptyDeclarations {
		return true
	}
	return false
}

func (a *analyzer) processStruct(pass *analysis.Pass, lit *ast.CompositeLit, structTyp *types.Struct, info *typeInfo, comments []*ast.CommentGroup) (*token.Pos, string) {
	shouldProcess := a.shouldProcessType(info)
	if shouldProcess && hasDirective(comments, directiveIgnore) {
		return nil, ""
	}
	if !shouldProcess && !hasDirective(comments, directiveEnforce) {
		return nil, ""
	}
	isSamePackage := info.PackagePath == pass.Pkg.Path()
	if f := a.structFields.get(structTyp).skipped(lit, !isSamePackage); len(f) > 0 {
		pos := lit.Pos()
		if len(f) == 1 {
			return &pos, fmt.Sprintf("%s is missing field %s", info.ShortString(), f.String())
		}
		return &pos, fmt.Sprintf("%s is missing fields %s", info.ShortString(), f.String())
	}
	return nil, ""
}

func (a *analyzer) shouldProcessType(info *typeInfo) bool {
	if len(a.config.includePatterns) == 0 && len(a.config.excludePatterns) == 0 {
		return true
	}
	name := info.String()
	a.typeProcessingNeedMu.RLock()
	res, ok := a.typeProcessingNeed[name]
	a.typeProcessingNeedMu.RUnlock()
	if !ok {
		a.typeProcessingNeedMu.Lock()
		res = true
		if a.config.includePatterns != nil && !a.config.includePatterns.matchFullString(name) {
			res = false
		}
		if res && a.config.excludePatterns != nil && a.config.excludePatterns.matchFullString(name) {
			res = false
		}
		a.typeProcessingNeed[name] = res
		a.typeProcessingNeedMu.Unlock()
	}
	return res
}

type typeInfo struct {
	Name        string
	PackageName string
	PackagePath string
}

func (t typeInfo) String() string      { return t.PackagePath + "." + t.Name }
func (t typeInfo) ShortString() string { return t.PackageName + "." + t.Name }

func getStructType(pass *analysis.Pass, lit *ast.CompositeLit) (*types.Struct, *typeInfo, bool) {
	switch typ := types.Unalias(pass.TypesInfo.TypeOf(lit)).(type) {
	case *types.Named:
		if structTyp, ok := typ.Underlying().(*types.Struct); ok {
			pkg := typ.Obj().Pkg()
			return structTyp, &typeInfo{Name: typ.Obj().Name(), PackageName: pkg.Name(), PackagePath: pkg.Path()}, true
		}
		return nil, nil, false
	case *types.Struct:
		return typ, &typeInfo{Name: "<anonymous>", PackageName: pass.Pkg.Name(), PackagePath: pass.Pkg.Path()}, true
	default:
		return nil, nil, false
	}
}

func getCompositeLitRelatedComments(stack []ast.Node, cm ast.CommentMap) []*ast.CommentGroup {
	comments := make([]*ast.CommentGroup, 0)
	for i := len(stack) - 1; i >= 0; i-- {
		node := stack[i]
		switch tn := node.(type) {
		case *ast.CompositeLit:
			comments = append(comments, cm[node]...)
			comments = append(comments, cm[tn.Type]...)
		case *ast.ReturnStmt, *ast.IndexExpr, *ast.CallExpr, *ast.UnaryExpr, *ast.AssignStmt,
			*ast.DeclStmt, *ast.GenDecl, *ast.ValueSpec, *ast.KeyValueExpr:
			comments = append(comments, cm[node]...)
		default:
			return comments
		}
	}
	return comments
}

func isChildOfVariableDeclaration(stack []ast.Node) bool {
	if len(stack) < 2 {
		return false
	}
	for i := len(stack) - 1; i > 0; i-- {
		switch p := stack[i-1].(type) {
		case *ast.AssignStmt:
			if p.Tok == token.DEFINE {
				return true
			}
		case *ast.ValueSpec:
			return true
		case *ast.UnaryExpr:
			if p.Op == token.AND {
				continue
			}
			return false
		default:
			return false
		}
	}
	return false
}

func getParentReturnStmt(stack []ast.Node) (*ast.ReturnStmt, bool) {
	if len(stack) < 2 {
		return nil, false
	}
	for i := len(stack) - 1; i > 0; i-- {
		switch p := stack[i-1].(type) {
		case *ast.ReturnStmt:
			return p, true
		case *ast.UnaryExpr:
			if p.Op == token.AND {
				continue
			}
			return nil, false
		default:
			return nil, false
		}
	}
	return nil, false
}

var errorIface = types.Universe.Lookup("error").Type().Underlying().(*types.Interface)

func isErrorReturnStatement(pass *analysis.Pass, n *ast.ReturnStmt, currentNode ast.Node) bool {
	if len(n.Results) == 0 {
		return false
	}
	for i := len(n.Results) - 1; i >= 0; i-- {
		ri := n.Results[i]
		if ri == currentNode {
			continue
		}
		switch ri := ri.(type) {
		case *ast.Ident:
			if ri.Name == "nil" {
				continue
			}
		case *ast.UnaryExpr:
			if ri.X == currentNode {
				continue
			}
		}
		resultType := pass.TypesInfo.TypeOf(ri)
		if resultType != nil && types.Implements(resultType, errorIface) {
			return true
		}
	}
	return false
}

type commentCache struct {
	comments map[*ast.File]ast.CommentMap
	mu       sync.RWMutex
}

func (c *commentCache) get(fset *token.FileSet, f *ast.File) ast.CommentMap {
	c.mu.RLock()
	if cm, ok := c.comments[f]; ok {
		c.mu.RUnlock()
		return cm
	}
	c.mu.RUnlock()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.comments == nil {
		c.comments = make(map[*ast.File]ast.CommentMap)
	}
	cm := ast.NewCommentMap(fset, f, f.Comments)
	c.comments[f] = cm
	return cm
}

type fieldsCache struct {
	fields map[*types.Struct]fields
	mu     sync.RWMutex
}

func (c *fieldsCache) get(typ *types.Struct) fields {
	c.mu.RLock()
	fs, ok := c.fields[typ]
	c.mu.RUnlock()
	if ok {
		return fs
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fields == nil {
		c.fields = make(map[*types.Struct]fields)
	}
	fs = newFields(typ)
	c.fields[typ] = fs
	return fs
}

type patternList []*regexp.Regexp

func newPatternList(patterns []string) (patternList, error) {
	if len(patterns) == 0 {
		return nil, nil
	}
	list := make(patternList, 0, len(patterns))
	for _, p := range patterns {
		if p == "" {
			return nil, fmt.Errorf("empty regular expression is not allowed")
		}
		re, err := regexp.Compile(p)
		if err != nil {
			return nil, fmt.Errorf("failed to compile regular expression: %w", err)
		}
		list = append(list, re)
	}
	return list, nil
}

func (l patternList) matchFullString(str string) bool {
	for _, re := range l {
		if m := re.FindStringSubmatch(str); len(m) > 0 && m[0] == str {
			return true
		}
	}
	return false
}

type directive string

const (
	directivePrefix  = `//exhaustruct:`
	directiveIgnore  = directive(directivePrefix + `ignore`)
	directiveEnforce = directive(directivePrefix + `enforce`)
)

func hasDirective(comments []*ast.CommentGroup, expected directive) bool {
	for _, cg := range comments {
		for _, line := range cg.List {
			if strings.HasPrefix(line.Text, string(expected)) {
				return true
			}
		}
	}
	return false
}

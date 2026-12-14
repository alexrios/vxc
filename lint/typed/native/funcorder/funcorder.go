// Package funcorder is the funcorder analyzer of github.com/manuelarte/funcorder v0.6.0, owned by vxc: constructors after
// their struct and before its methods, exported methods and functions before the unexported ones, optionally sorted.
package funcorder

import (
	"cmp"
	"fmt"
	"go/ast"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

const docURL = "https://github.com/manuelarte/funcorder"

const (
	constructorURL  = docURL + "?tab=readme-ov-file#check-constructors-functions-are-placed-after-struct-declaration"
	exportedURL     = docURL + "?tab=readme-ov-file#check-exported-methods-are-placed-before-unexported-methods"
	funcOrderURL    = docURL + "?tab=readme-ov-file#check-exported-functions-are-placed-before-unexported-functions"
	alphabeticalURL = docURL + "?tab=readme-ov-file#check-constructorsmethods-are-sorted-alphabetically"
)

// Analyzer is funcorder with golangci-lint's default settings.
var Analyzer = New(typedapi.FuncorderSettings{})

// New returns the analyzer for the settings; a nil constructor or struct-method setting keeps that check on.
func New(s typedapi.FuncorderSettings) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name:     "funcorder",
		Doc:      "checks the order of functions, methods, and constructors",
		URL:      docURL,
		Requires: []*analysis.Analyzer{inspect.Analyzer},
		Run: func(pass *analysis.Pass) (any, error) {
			insp, ok := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
			if !ok {
				return nil, nil
			}
			c := checks{
				constructor:  s.Constructor == nil || *s.Constructor,
				structMethod: s.StructMethod == nil || *s.StructMethod,
				alphabetical: s.Alphabetical,
				function:     s.Function,
			}
			insp.Preorder([]ast.Node{(*ast.File)(nil)}, func(n ast.Node) {
				if f, ok := n.(*ast.File); ok {
					c.file(pass, f)
				}
			})
			return nil, nil
		},
	}
}

// Configure builds the analyzer from the linters.settings.funcorder entries of the configuration.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.FuncorderSettings]("funcorder", m)
	if err != nil {
		return nil, fmt.Errorf("funcorder settings: %w", err)
	}
	return New(s), nil
}

type checks struct {
	constructor  bool
	structMethod bool
	alphabetical bool
	function     bool
}

type structInfo struct {
	spec         *ast.TypeSpec
	constructors []*ast.FuncDecl
	methods      []*ast.FuncDecl
}

func (c checks) file(pass *analysis.Pass, f *ast.File) {
	structs := map[string]*structInfo{}
	var topLevel []*ast.FuncDecl
	get := func(name string) *structInfo {
		if s, ok := structs[name]; ok {
			return s
		}
		s := &structInfo{}
		structs[name] = s
		return s
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.FuncDecl:
			if c.function && node.Recv == nil {
				topLevel = append(topLevel, node)
			}
			if ret := constructorReturn(node); ret != nil {
				s := get(ret.Name)
				s.constructors = append(s.constructors, node)
			} else if recv := methodReceiver(node); recv != nil {
				s := get(recv.Name)
				s.methods = append(s.methods, node)
			}
		case *ast.TypeSpec:
			get(node.Name.Name).spec = node
		}
		return true
	})
	for _, s := range structs {
		if s.spec != nil {
			c.analyzeStruct(pass, s)
		}
	}
	if c.function {
		analyzeFunctions(pass, topLevel)
	}
}

func (c checks) analyzeStruct(pass *analysis.Pass, s *structInfo) {
	slices.SortFunc(s.methods, func(a, b *ast.FuncDecl) int { return cmp.Compare(a.Pos(), b.Pos()) })
	if c.constructor {
		for i, ctor := range s.constructors {
			if ctor.Pos() < s.spec.Pos() {
				pass.Report(analysis.Diagnostic{
					Pos:     ctor.Pos(),
					URL:     constructorURL,
					Message: fmt.Sprintf("constructor %q for struct %q should be placed after the struct declaration", ctor.Name, s.spec.Name),
				})
			}
			if len(s.methods) > 0 && ctor.Pos() > s.methods[0].Pos() {
				pass.Report(analysis.Diagnostic{
					Pos:     ctor.Pos(),
					URL:     constructorURL,
					Message: fmt.Sprintf("constructor %q for struct %q should be placed before struct method %q", ctor.Name, s.spec.Name, s.methods[0].Name),
				})
			}
			if c.alphabetical && i < len(s.constructors)-1 && s.constructors[i].Name.Name > s.constructors[i+1].Name.Name {
				pass.Report(analysis.Diagnostic{
					Pos:     s.constructors[i+1].Pos(),
					URL:     alphabeticalURL,
					Message: fmt.Sprintf("constructor %q for struct %q should be placed before constructor %q", s.constructors[i+1].Name.Name, s.spec.Name, s.constructors[i].Name.Name),
				})
			}
		}
	}
	if c.structMethod {
		analyzeMethodOrder(pass, s)
		if c.alphabetical {
			var exported, unexported []*ast.FuncDecl
			for _, m := range s.methods {
				if m.Name.IsExported() {
					exported = append(exported, m)
				} else {
					unexported = append(unexported, m)
				}
			}
			sortedReport(pass, s.spec, exported)
			sortedReport(pass, s.spec, unexported)
		}
	}
}

func analyzeMethodOrder(pass *analysis.Pass, s *structInfo) {
	var lastExported *ast.FuncDecl
	for _, m := range s.methods {
		if !m.Name.IsExported() {
			continue
		}
		if lastExported == nil || lastExported.Pos() < m.Pos() {
			lastExported = m
		}
	}
	if lastExported != nil {
		for _, m := range s.methods {
			if m.Name.IsExported() || m.Pos() >= lastExported.Pos() {
				continue
			}
			pass.Report(analysis.Diagnostic{
				Pos:     m.Pos(),
				URL:     exportedURL,
				Message: fmt.Sprintf("unexported method %q for struct %q should be placed after the exported method %q", m.Name, s.spec.Name, lastExported.Name),
			})
		}
	}
}

func sortedReport(pass *analysis.Pass, spec *ast.TypeSpec, methods []*ast.FuncDecl) {
	for i := 0; i < len(methods)-1; i++ {
		if methods[i].Name.Name > methods[i+1].Name.Name {
			pass.Report(analysis.Diagnostic{
				Pos:     methods[i+1].Pos(),
				URL:     alphabeticalURL,
				Message: fmt.Sprintf("method %q for struct %q should be placed before method %q", methods[i+1].Name.Name, spec.Name, methods[i].Name.Name),
			})
		}
	}
}

func analyzeFunctions(pass *analysis.Pass, funcs []*ast.FuncDecl) {
	var lastExported *ast.FuncDecl
	for _, fn := range funcs {
		if fn.Name.Name == "init" || !fn.Name.IsExported() {
			continue
		}
		if lastExported == nil || fn.Pos() > lastExported.Pos() {
			lastExported = fn
		}
	}
	if lastExported == nil {
		return
	}
	for _, fn := range funcs {
		if fn.Name.Name == "init" || fn.Name.IsExported() || fn.Pos() >= lastExported.Pos() {
			continue
		}
		pass.Report(analysis.Diagnostic{
			Pos:     fn.Pos(),
			URL:     funcOrderURL,
			Message: fmt.Sprintf("unexported function %q should be placed after the exported function %q", fn.Name, lastExported.Name),
		})
	}
}

func constructorReturn(fn *ast.FuncDecl) *ast.Ident {
	if !fn.Name.IsExported() || fn.Recv != nil || fn.Type.Results == nil || len(fn.Type.Results.List) == 0 {
		return nil
	}
	lower := strings.ToLower(fn.Name.Name)
	for _, prefix := range []string{"new", "must"} {
		if strings.HasPrefix(lower, prefix) && len(fn.Name.Name) > len(prefix) {
			return identOf(fn.Type.Results.List[0].Type)
		}
	}
	return nil
}

func methodReceiver(fn *ast.FuncDecl) *ast.Ident {
	if fn.Recv == nil || len(fn.Recv.List) != 1 {
		return nil
	}
	return identOf(fn.Recv.List[0].Type)
}

func identOf(expr ast.Expr) *ast.Ident {
	switch e := expr.(type) {
	case *ast.StarExpr:
		return identOf(e.X)
	case *ast.Ident:
		return e
	default:
		return nil
	}
}

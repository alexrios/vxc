// Package forbidigo is the forbidigo analyzer of github.com/ashanbrown/forbidigo v2.3.1, owned by vxc: it reports uses of
// identifiers that match a forbid pattern, with golangci-lint's forbidigo settings.
package forbidigo

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/printer"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer reports what the hosted forbidigo reports with its default pattern.
var Analyzer, _ = New(typedapi.ForbidigoSettings{})

// New returns the analyzer with golangci-lint's forbidigo settings; nil exclude-godoc-examples keeps true.
func New(s typedapi.ForbidigoSettings) (*analysis.Analyzer, error) {
	ps := defaultPatterns
	if len(s.Forbid) > 0 {
		compiled, err := compilePatterns(s.Forbid)
		if err != nil {
			return nil, err
		}
		ps = func() []pattern { return compiled }
	}
	excludeGodoc := s.ExcludeGodocExamples == nil || *s.ExcludeGodocExamples
	analyzeTypes := s.AnalyzeTypes
	return &analysis.Analyzer{
		Name: "forbidigo",
		Doc:  "reports uses of forbidden identifiers, with golangci-lint's forbidigo settings and wording",
		Run: func(pass *analysis.Pass) (any, error) {
			patterns := ps()
			var info *types.Info
			if analyzeTypes {
				info = pass.TypesInfo
			}
			for _, f := range pass.Files {
				if excludeGodoc && wholeFileExample(pass.Fset, f) {
					continue
				}
				v := &visitor{fset: pass.Fset, info: info, patterns: patterns, excludeGodoc: excludeGodoc, isTestFile: isTestFile(pass.Fset, f)}
				ast.Walk(v, f)
				for _, i := range v.issues {
					pass.Report(analysis.Diagnostic{Pos: i.pos, Message: i.details()})
				}
			}
			return struct{}{}, nil
		},
	}, nil
}

// Configure builds the analyzer from the linters.settings.forbidigo entries of the configuration.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.ForbidigoSettings]("forbidigo", m)
	if err != nil {
		return nil, err
	}
	return New(s)
}

type issue struct {
	identifier string
	pattern    string
	msg        string
	pos        token.Pos
}

func (i issue) details() string {
	explanation := fmt.Sprintf(" by pattern `%s`", i.pattern)
	if i.msg != "" {
		explanation = fmt.Sprintf(" because %q", i.msg)
	}
	return fmt.Sprintf("use of `%s` forbidden", i.identifier) + explanation
}

type visitor struct {
	fset         *token.FileSet
	info         *types.Info
	patterns     []pattern
	excludeGodoc bool
	isTestFile   bool
	issues       []issue
}

func (v *visitor) Visit(node ast.Node) ast.Visitor {
	switch node := node.(type) {
	case *ast.FuncDecl:
		isGodocExample := v.isTestFile && node.Recv == nil && node.Name != nil && strings.HasPrefix(node.Name.Name, "Example")
		if isGodocExample && v.excludeGodoc {
			return nil
		}
		ast.Walk(v, node.Type)
		if node.Body != nil {
			ast.Walk(v, node.Body)
		}
		return nil
	case *ast.ValueSpec:
		if node.Type != nil {
			ast.Walk(v, node.Type)
		}
		for _, x := range node.Values {
			ast.Walk(v, x)
		}
		return nil
	case *ast.ImportSpec:
		return nil
	case *ast.TypeSpec:
		if node.TypeParams != nil {
			ast.Walk(v, node.TypeParams)
		}
		ast.Walk(v, node.Type)
		return nil
	case *ast.Field:
		if node.Type != nil {
			ast.Walk(v, node.Type)
		}
		return nil
	case *ast.SelectorExpr, *ast.Ident:
	default:
		return v
	}

	srcText := v.textFor(node)
	matchTexts, pkgText := v.expandMatchText(node, srcText)
	for _, p := range v.patterns {
		if p.matches(matchTexts) && (p.pkg == "" || p.pkgRe.MatchString(pkgText)) {
			v.issues = append(v.issues, issue{identifier: srcText, pattern: p.re.String(), msg: p.msg, pos: node.Pos()})
		}
	}

	if selector, isSelector := node.(*ast.SelectorExpr); isSelector {
		if _, leftSideIsIdentifier := selector.X.(*ast.Ident); !leftSideIsIdentifier {
			return v
		}
	}
	return nil
}

func (v *visitor) textFor(node ast.Node) string {
	buf := new(bytes.Buffer)
	if err := printer.Fprint(buf, v.fset, node); err != nil {
		return ""
	}
	return buf.String()
}

func (v *visitor) expandMatchText(node ast.Node, srcText string) (matchTexts []string, pkgText string) {
	matchTexts = []string{srcText}
	if v.info == nil {
		return matchTexts, pkgText
	}

	switch node := node.(type) {
	case *ast.Ident:
		object, ok := v.info.Uses[node]
		if !ok {
			return matchTexts, pkgText
		}
		if pkg := object.Pkg(); pkg != nil {
			pkgText = pkg.Path()
			isMethod := false
			if signature, ok := object.Type().(*types.Signature); ok && signature.Recv() != nil {
				isMethod = true
			}
			if !isMethod {
				matchTexts = []string{pkg.Name() + "." + srcText, srcText}
			}
		}
	case *ast.SelectorExpr:
		selector := node.X
		field := node.Sel.Name
		if typeAndValue, ok := v.info.Types[selector]; ok {
			if typeName, pkgPath, ok := typeNameWithPackage(typeAndValue.Type); ok {
				matchTexts = []string{typeName + "." + field}
				pkgText = pkgPath
			} else {
				matchTexts = []string{}
			}
		}
		if ident, ok := selector.(*ast.Ident); ok {
			if object, hasUses := v.info.Uses[ident]; hasUses {
				switch object := object.(type) {
				case *types.PkgName:
					pkgText = object.Imported().Path()
					matchTexts = []string{object.Imported().Name() + "." + field}
				case *types.Var:
					if typeName, packageName, ok := typeNameWithPackage(object.Type()); ok {
						matchTexts = []string{typeName + "." + field}
						pkgText = packageName
					} else {
						matchTexts = []string{}
					}
				}
			}
		}
	}
	return matchTexts, pkgText
}

func typeNameWithPackage(t types.Type) (typeName, packagePath string, ok bool) {
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	switch t := t.(type) {
	case *types.Alias:
		return typeNameWithPackage(t.Rhs())
	case *types.Named:
		obj := t.Obj()
		pkg := obj.Pkg()
		if pkg == nil {
			return obj.Name(), "", true
		}
		return pkg.Name() + "." + obj.Name(), pkg.Path(), true
	default:
		return "", "", false
	}
}

func isTestFile(fset *token.FileSet, f *ast.File) bool {
	return strings.HasSuffix(fset.Position(f.Pos()).Filename, "_test.go")
}

func wholeFileExample(fset *token.FileSet, f *ast.File) bool {
	if !isTestFile(fset, f) || len(f.Decls) <= 1 {
		return false
	}
	examples := 0
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name == nil {
			continue
		}
		name := fn.Name.Name
		if strings.HasPrefix(name, "Test") || strings.HasPrefix(name, "Benchmark") {
			return false
		}
		if strings.HasPrefix(name, "Example") {
			examples++
		}
	}
	return examples == 1
}

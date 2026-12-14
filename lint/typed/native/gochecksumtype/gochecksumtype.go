// Package gochecksumtype is vxc's own port of the gochecksumtype analyzer of github.com/alecthomas/go-check-sumtype (MIT or Unlicense), with the same findings and messages as the hosted one.
// Sum types are declared with a //sumtype:decl comment above a sealed interface; sum types of imported packages are read from package facts.
package gochecksumtype

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer is gochecksumtype with golangci-lint's default settings.
var Analyzer, _ = newAnalyzer(typedapi.GochecksumtypeSettings{DefaultSignifiesExhaustive: true})

// Configure builds the analyzer from the linters.settings.gochecksumtype entry of the configuration.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeGochecksumtype(m)
	if err != nil {
		return nil, err
	}
	return newAnalyzer(s)
}

type cfg struct {
	defaultSignifiesExhaustive bool
	includeSharedInterfaces    bool
}

type sumTypeFact struct {
	Definitions []sumTypeDefinitionFact
}

type sumTypeDefinitionFact struct {
	TypeName string
	Variants []string
}

func (*sumTypeFact) AFact() {}

func (f *sumTypeFact) String() string {
	definitions := make([]string, 0, len(f.Definitions))
	for _, definition := range f.Definitions {
		definitions = append(definitions, fmt.Sprintf("%s %v", definition.TypeName, definition.Variants))
	}
	return fmt.Sprintf("sumTypeFact{%s}", strings.Join(definitions, "; "))
}

func newAnalyzer(s typedapi.GochecksumtypeSettings) (*analysis.Analyzer, error) {
	c := cfg{defaultSignifiesExhaustive: s.DefaultSignifiesExhaustive, includeSharedInterfaces: s.IncludeSharedInterfaces}
	return &analysis.Analyzer{
		Name:      "gochecksumtype",
		Doc:       "check exhaustiveness of sum type switch statements",
		Run:       func(pass *analysis.Pass) (any, error) { return run(withoutWorkingDir(pass), c) },
		FactTypes: []analysis.Fact{new(sumTypeFact)},
	}, nil
}

func withoutWorkingDir(pass *analysis.Pass) *analysis.Pass {
	wd, err := os.Getwd()
	if err != nil {
		return pass
	}
	prefix := wd + string(filepath.Separator)
	p := *pass
	report := pass.Report
	p.Report = func(d analysis.Diagnostic) {
		d.Message = strings.ReplaceAll(d.Message, prefix, "")
		report(d)
	}
	return &p
}

func run(pass *analysis.Pass, c cfg) (any, error) {
	decls, err := findSumTypeDecls(pass.Fset, pass.Files)
	if err != nil {
		return nil, err
	}

	defs, defErrs := findSumTypeDefs(pass, decls)
	for _, e := range defErrs {
		pass.Reportf(errorPos(e), "%s", e.Error())
	}

	fact := &sumTypeFact{Definitions: make([]sumTypeDefinitionFact, 0, len(defs))}
	for _, def := range defs {
		variantNames := make([]string, len(def.Variants))
		for i, v := range def.Variants {
			variantNames[i] = v.Name()
		}
		fact.Definitions = append(fact.Definitions, sumTypeDefinitionFact{
			TypeName: def.Decl.TypeName,
			Variants: variantNames,
		})
	}
	if len(fact.Definitions) > 0 {
		pass.ExportPackageFact(fact)
	}

	for _, pkg := range pass.Pkg.Imports() {
		var fact sumTypeFact
		if pass.ImportPackageFact(pkg, &fact) {
			defs = append(defs, factToTypeDefs(pass.Fset, pkg, &fact)...)
		}
	}

	for _, astfile := range pass.Files {
		for _, err := range checkFile(pass, astfile, defs, c) {
			pass.Reportf(errorPos(err), "%s", err.Error())
		}
	}
	return nil, nil
}

func checkFile(pass *analysis.Pass, astfile *ast.File, defs []sumTypeDef, c cfg) (errs []error) {
	ast.Inspect(astfile, func(n ast.Node) bool {
		swtch, ok := n.(*ast.TypeSwitchStmt)
		if !ok {
			return true
		}
		if err := checkSwitch(pass, defs, swtch, c); err != nil {
			errs = append(errs, err)
		}
		return true
	})
	return errs
}

func errorPos(err error) token.Pos {
	var pe posError
	if errors.As(err, &pe) {
		return pe.Pos()
	}
	return token.NoPos
}

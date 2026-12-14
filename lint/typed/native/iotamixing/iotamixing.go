// Package iotamixing is the iotamixing analyzer of github.com/AdminBenni/iota-mixing v1.0.0, owned by vxc: it reports const
// blocks that mix an iota with other values, with golangci-lint's report-individual setting.
package iotamixing

import (
	"go/ast"
	"go/token"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer reports the const blocks mixing an iota with values, one diagnostic per block.
var Analyzer = newAnalyzer(false)

// Configure builds the analyzer from a linters.settings.iotamixing entry.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.IotamixingSettings]("iotamixing", m)
	if err != nil {
		return nil, err
	}
	return newAnalyzer(s.ReportIndividual), nil
}

func newAnalyzer(reportIndividual bool) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name:     "iotamixing",
		Doc:      "checks if iotas are being used in const blocks with other non-iota declarations.",
		Requires: []*analysis.Analyzer{inspect.Analyzer},
		Run: func(pass *analysis.Pass) (any, error) {
			return run(pass, reportIndividual)
		},
	}
}

func run(pass *analysis.Pass, reportIndividual bool) (any, error) {
	insp := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	insp.Preorder([]ast.Node{(*ast.GenDecl)(nil)}, func(node ast.Node) {
		decl := node.(*ast.GenDecl)
		if decl.Tok != token.CONST {
			return
		}
		checkConstDeclaration(decl, pass, reportIndividual)
	})
	return nil, nil
}

func checkConstDeclaration(decl *ast.GenDecl, pass *analysis.Pass, reportIndividual bool) {
	iotaFound := false
	valued := make([]*ast.ValueSpec, 0, len(decl.Specs))
	for _, spec := range decl.Specs {
		if specVal, ok := spec.(*ast.ValueSpec); ok {
			iotaFound, valued = checkValueSpec(specVal, iotaFound, valued)
		}
	}
	if !iotaFound {
		return
	}
	if reportIndividual {
		for _, value := range valued {
			pass.Reportf(
				value.Pos(),
				"%s is a const with r-val in same const block as iota. keep iotas in separate const blocks",
				getName(value),
			)
		}
		return
	}
	if len(valued) == 0 {
		return
	}
	pass.Reportf(decl.Pos(), "iota mixing. keep iotas in separate blocks to consts with r-val")
}

func checkValueSpec(spec *ast.ValueSpec, iotaFound bool, valued []*ast.ValueSpec) (bool, []*ast.ValueSpec) {
	for _, expr := range spec.Values {
		if idn, ok := expr.(*ast.Ident); ok && idn.Name == "iota" {
			return true, valued
		}
	}
	if len(spec.Values) > 0 {
		return iotaFound, append(valued, spec)
	}
	return iotaFound, valued
}

func getName(spec *ast.ValueSpec) string {
	sb := strings.Builder{}
	for i, ident := range spec.Names {
		sb.WriteString(ident.Name)
		if i < len(spec.Names)-1 {
			sb.WriteString(", ")
		}
	}
	return sb.String()
}

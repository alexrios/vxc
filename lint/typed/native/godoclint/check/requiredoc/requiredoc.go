// Package requiredoc provides a checker that requires symbols to have godocs.
package requiredoc

import (
	"go/ast"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/model"
	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/util"
)

const requireDocRule = model.RequireDocRule

var ruleSet = model.RuleSet{}.Add(requireDocRule)

// RequireDocChecker checks required godocs.
type RequireDocChecker struct{}

// NewRequireDocChecker returns a new instance of the corresponding checker.
func NewRequireDocChecker() *RequireDocChecker {
	return &RequireDocChecker{}
}

// GetCoveredRules implements the corresponding interface method.
func (r *RequireDocChecker) GetCoveredRules() model.RuleSet {
	return ruleSet
}

// Apply implements the corresponding interface method.
func (r *RequireDocChecker) Apply(actx *model.AnalysisContext) error {
	includeTests := actx.Config.GetRuleOptions().RequireDocIncludeTests
	requirePublic := !actx.Config.GetRuleOptions().RequireDocIgnoreExported
	requirePrivate := !actx.Config.GetRuleOptions().RequireDocIgnoreUnexported

	if !requirePublic && !requirePrivate {
		return nil
	}

	for _, ir := range util.AnalysisApplicableFiles(actx, includeTests, model.RuleSet{}.Add(requireDocRule)) {
		for _, decl := range ir.SymbolDecl {
			isExported := ast.IsExported(decl.Name)
			if decl.IsMethod && decl.MethodRecvBaseTypeName != "" {
				isExported = isExported && ast.IsExported(decl.MethodRecvBaseTypeName)
			}

			if isExported && !requirePublic || !isExported && !requirePrivate {
				continue
			}

			if decl.Name == "_" {
				continue
			}

			if decl.Doc != nil && (decl.Doc.DisabledRules.All || decl.Doc.DisabledRules.Rules.Has(requireDocRule)) {
				continue
			}

			if decl.Kind == model.SymbolDeclKindBad {
				continue
			}

			if decl.Kind == model.SymbolDeclKindFunc {
				if decl.Doc == nil || decl.Doc.Text == "" {
					reportRange(actx.Pass, decl.Ident)
				}
				continue
			}

			if decl.Doc != nil && decl.Doc.Text != "" {
				continue
			}

			if decl.TrailingDoc != nil && decl.TrailingDoc.Text != "" {
				continue
			}

			if decl.ParentDoc != nil && decl.ParentDoc.Text != "" {
				continue
			}

			reportRange(actx.Pass, decl.Ident)
		}
	}
	return nil
}

func reportRange(pass *analysis.Pass, ident *ast.Ident) {
	pass.ReportRangef(ident, "symbol should have a godoc (%q)", ident.Name)
}

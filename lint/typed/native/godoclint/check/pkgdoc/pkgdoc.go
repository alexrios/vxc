// Package pkgdoc provides a checker for package godocs.
package pkgdoc

import (
	"go/ast"
	"strings"

	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/check/shared"
	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/model"
	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/util"
)

const (
	pkgDocRule        = model.PkgDocRule
	singlePkgDocRule  = model.SinglePkgDocRule
	requirePkgDocRule = model.RequirePkgDocRule
)

var ruleSet = model.RuleSet{}.Add(
	pkgDocRule,
	singlePkgDocRule,
	requirePkgDocRule,
)

// PkgDocChecker checks package godocs.
type PkgDocChecker struct{}

// NewPkgDocChecker returns a new instance of the corresponding checker.
func NewPkgDocChecker() *PkgDocChecker {
	return &PkgDocChecker{}
}

// GetCoveredRules implements the corresponding interface method.
func (r *PkgDocChecker) GetCoveredRules() model.RuleSet {
	return ruleSet
}

// Apply implements the corresponding interface method.
func (r *PkgDocChecker) Apply(actx *model.AnalysisContext) error {
	checkPkgDocRule(actx)
	checkSinglePkgDocRule(actx)
	checkRequirePkgDocRule(actx)
	return nil
}

const (
	commandPkgName     = "main"
	commandTestPkgName = "main_test"
)

func checkPkgDocRule(actx *model.AnalysisContext) {
	if !actx.Config.IsAnyRuleApplicable(model.RuleSet{}.Add(pkgDocRule)) {
		return
	}

	includeTests := actx.Config.GetRuleOptions().PkgDocIncludeTests

	for f, ir := range util.AnalysisApplicableFiles(actx, includeTests, model.RuleSet{}.Add(pkgDocRule)) {
		if ir.PackageDoc == nil {
			continue
		}

		if ir.PackageDoc.DisabledRules.All || ir.PackageDoc.DisabledRules.Rules.Has(pkgDocRule) {
			continue
		}

		if f.Name.Name == commandPkgName || f.Name.Name == commandTestPkgName {
			continue
		}

		if ir.PackageDoc.Text == "" {
			continue
		}

		if shared.HasDeprecatedParagraph(ir.PackageDoc.Parsed.Content) {
			continue
		}

		if expectedPrefix, ok := checkPkgDocPrefix(ir.PackageDoc.Text, f.Name.Name); !ok {
			actx.Pass.Reportf(ir.PackageDoc.CG.Pos(), "package godoc should start with %q", expectedPrefix+" ")
		}
	}
}

func checkPkgDocPrefix(text, packageName string) (string, bool) {
	expectedPrefix := "Package " + packageName
	if !strings.HasPrefix(text, expectedPrefix) {
		return expectedPrefix, false
	}
	rest := text[len(expectedPrefix):]
	return expectedPrefix, rest == "" || rest[0] == ' ' || rest[0] == '\t' || rest[0] == '\r' || rest[0] == '\n'
}

func checkSinglePkgDocRule(actx *model.AnalysisContext) {
	if !actx.Config.IsAnyRuleApplicable(model.RuleSet{}.Add(singlePkgDocRule)) {
		return
	}

	includeTests := actx.Config.GetRuleOptions().SinglePkgDocIncludeTests

	documentedPkgs := make(map[string][]*ast.File, 2)

	for f, ir := range util.AnalysisApplicableFiles(actx, includeTests, model.RuleSet{}.Add(singlePkgDocRule)) {
		if ir.PackageDoc == nil || ir.PackageDoc.Text == "" {
			continue
		}

		if ir.PackageDoc.DisabledRules.All || ir.PackageDoc.DisabledRules.Rules.Has(singlePkgDocRule) {
			continue
		}

		pkg := f.Name.Name
		if _, ok := documentedPkgs[pkg]; !ok {
			documentedPkgs[pkg] = make([]*ast.File, 0, 2)
		}
		documentedPkgs[pkg] = append(documentedPkgs[pkg], f)
	}

	for pkg, fs := range documentedPkgs {
		if len(fs) < 2 {
			continue
		}
		for _, f := range fs {
			ir := actx.InspectorResult.Files[f]
			actx.Pass.Reportf(ir.PackageDoc.CG.Pos(), "package has more than one godoc (%q)", pkg)
		}
	}
}

func checkRequirePkgDocRule(actx *model.AnalysisContext) {
	if !actx.Config.IsAnyRuleApplicable(model.RuleSet{}.Add(requirePkgDocRule)) {
		return
	}

	includeTests := actx.Config.GetRuleOptions().RequirePkgDocIncludeTests

	pkgFiles := make(map[string][]*ast.File, 2)

	for f := range util.AnalysisApplicableFiles(actx, includeTests, model.RuleSet{}.Add(requirePkgDocRule)) {
		pkg := f.Name.Name
		if _, ok := pkgFiles[pkg]; !ok {
			pkgFiles[pkg] = make([]*ast.File, 0, len(actx.Pass.Files))
		}
		pkgFiles[pkg] = append(pkgFiles[pkg], f)
	}

	for pkg, fs := range pkgFiles {
		pkgHasGodoc := false
		for _, f := range fs {
			ir := actx.InspectorResult.Files[f]

			if ir.PackageDoc == nil || ir.PackageDoc.Text == "" {
				continue
			}

			if ir.PackageDoc.DisabledRules.All || ir.PackageDoc.DisabledRules.Rules.Has(requirePkgDocRule) {
				continue
			}

			pkgHasGodoc = true
			break
		}

		if pkgHasGodoc {
			continue
		}

		actx.Pass.Reportf(fs[0].Name.Pos(), "package should have a godoc (%q)", pkg)
	}
}

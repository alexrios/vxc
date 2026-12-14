// Package startwithname provides a checker for godocs starting with the
// symbol name.
package startwithname

import (
	"go/ast"
	"regexp"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/check/shared"
	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/model"
	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/util"
)

const startWithNameRule = model.StartWithNameRule

var ruleSet = model.RuleSet{}.Add(startWithNameRule)

// StartWithNameChecker checks starter of godocs.
type StartWithNameChecker struct{}

// NewStartWithNameChecker returns a new instance of the corresponding checker.
func NewStartWithNameChecker() *StartWithNameChecker {
	return &StartWithNameChecker{}
}

// GetCoveredRules implements the corresponding interface method.
func (r *StartWithNameChecker) GetCoveredRules() model.RuleSet {
	return ruleSet
}

// Apply implements the corresponding interface method.
func (r *StartWithNameChecker) Apply(actx *model.AnalysisContext) error {
	if !actx.Config.IsAnyRuleApplicable(model.RuleSet{}.Add(startWithNameRule)) {
		return nil
	}

	includeTests := actx.Config.GetRuleOptions().StartWithNameIncludeTests
	includePrivate := actx.Config.GetRuleOptions().StartWithNameIncludeUnexported

	for _, ir := range util.AnalysisApplicableFiles(actx, includeTests, model.RuleSet{}.Add(startWithNameRule)) {
		for _, decl := range ir.SymbolDecl {
			isExported := ast.IsExported(decl.Name)
			if decl.IsMethod && decl.MethodRecvBaseTypeName != "" {
				isExported = isExported && ast.IsExported(decl.MethodRecvBaseTypeName)
			}

			if !isExported && !includePrivate {
				continue
			}

			if decl.Name == "_" {
				continue
			}

			if decl.Kind == model.SymbolDeclKindBad {
				continue
			}

			if decl.Doc == nil || decl.Doc.Text == "" {
				continue
			}

			if decl.Doc.DisabledRules.All || decl.Doc.DisabledRules.Rules.Has(startWithNameRule) {
				continue
			}

			if decl.MultiNameDecl {
				continue
			}

			if shared.HasDeprecatedParagraph(decl.Doc.Parsed.Content) {
				continue
			}

			if matchSymbolName(decl.Doc.Text, decl.Name) {
				continue
			}

			actx.Pass.ReportRangef(&decl.Doc.CG, "godoc should start with symbol name (%q)", decl.Name)
		}
	}
	return nil
}

var startPattern = sync.OnceValues(func() (*regexp.Regexp, int) {
	re := regexp.MustCompile(`^(?:(A|a|AN|An|an|THE|The|the) )?(?P<symbol_name>.+?)\b`)
	return re, re.SubexpIndex("symbol_name")
})

func matchSymbolName(text, symbol string) bool {
	head, _, _ := strings.Cut(text, "\n")
	head, _ = strings.CutPrefix(head, "\r")
	head = strings.SplitN(head, " ", 2)[0]
	head = strings.SplitN(head, "\t", 2)[0]

	if head == symbol {
		return true
	}

	re, symbolName := startPattern()
	match := re.FindStringSubmatch(text)
	if match == nil {
		return false
	}
	return match[symbolName] == symbol
}

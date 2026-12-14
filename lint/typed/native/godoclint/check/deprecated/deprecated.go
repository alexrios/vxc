// Package deprecated provides a checker for correct usage of deprecation
// markers.
package deprecated

import (
	"go/ast"
	"go/doc/comment"
	"regexp"

	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/model"
	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/util"
)

const deprecatedRule = model.DeprecatedRule

var ruleSet = model.RuleSet{}.Add(deprecatedRule)

// DeprecatedChecker checks correct usage of "Deprecated:" markers.
type DeprecatedChecker struct{}

// NewDeprecatedChecker returns a new instance of the corresponding checker.
func NewDeprecatedChecker() *DeprecatedChecker {
	return &DeprecatedChecker{}
}

// GetCoveredRules implements the corresponding interface method.
func (r *DeprecatedChecker) GetCoveredRules() model.RuleSet {
	return ruleSet
}

// Apply implements the corresponding interface method.
func (r *DeprecatedChecker) Apply(actx *model.AnalysisContext) error {
	docs := make(map[*model.CommentGroup]struct{}, 10*len(actx.InspectorResult.Files))

	for _, ir := range util.AnalysisApplicableFiles(actx, false, model.RuleSet{}.Add(deprecatedRule)) {
		if ir.PackageDoc != nil {
			docs[ir.PackageDoc] = struct{}{}
		}

		for _, sd := range ir.SymbolDecl {
			isExported := ast.IsExported(sd.Name)
			if !isExported {
				continue
			}

			if sd.ParentDoc != nil {
				docs[sd.ParentDoc] = struct{}{}
			}
			if sd.Doc == nil {
				continue
			}
			docs[sd.Doc] = struct{}{}
		}
	}

	for doc := range docs {
		checkDeprecations(actx, doc)
	}
	return nil
}

var probableDeprecationRE = regexp.MustCompile(`(?i)^deprecated:.?`)

const correctDeprecationMarker = "Deprecated: "

func checkDeprecations(actx *model.AnalysisContext, doc *model.CommentGroup) {
	if doc.DisabledRules.All || doc.DisabledRules.Rules.Has(deprecatedRule) {
		return
	}

	for _, block := range doc.Parsed.Content {
		par, ok := block.(*comment.Paragraph)
		if !ok || len(par.Text) == 0 {
			continue
		}
		text, ok := par.Text[0].(comment.Plain)
		if !ok {
			continue
		}

		if match := probableDeprecationRE.FindString(string(text)); match == "" || match == correctDeprecationMarker {
			continue
		}

		actx.Pass.ReportRangef(&doc.CG, "deprecation note should be formatted as %q", correctDeprecationMarker)
		break
	}
}

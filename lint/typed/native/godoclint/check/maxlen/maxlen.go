// Package maxlen provides a checker for maximum line length of godocs.
package maxlen

import (
	"fmt"
	gdc "go/doc/comment"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/model"
	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/util"
)

const maxLenRule = model.MaxLenRule

var ruleSet = model.RuleSet{}.Add(maxLenRule)

// MaxLenChecker checks maximum line length of godocs.
type MaxLenChecker struct{}

// NewMaxLenChecker returns a new instance of the corresponding checker.
func NewMaxLenChecker() *MaxLenChecker {
	return &MaxLenChecker{}
}

// GetCoveredRules implements the corresponding interface method.
func (r *MaxLenChecker) GetCoveredRules() model.RuleSet {
	return ruleSet
}

// Apply implements the corresponding interface method.
func (r *MaxLenChecker) Apply(actx *model.AnalysisContext) error {
	includeTests := actx.Config.GetRuleOptions().MaxLenIncludeTests
	maxLen := int(actx.Config.GetRuleOptions().MaxLenLength)
	ignoreRegexps := actx.Config.GetRuleOptions().MaxLenIgnorePatterns

	docs := make(map[*model.CommentGroup]struct{}, 10*len(actx.InspectorResult.Files))

	for _, ir := range util.AnalysisApplicableFiles(actx, includeTests, model.RuleSet{}.Add(maxLenRule)) {
		if ir.PackageDoc != nil {
			docs[ir.PackageDoc] = struct{}{}
		}

		for _, sd := range ir.SymbolDecl {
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
		checkMaxLen(actx, doc, maxLen, ignoreRegexps)
	}
	return nil
}

func checkMaxLen(actx *model.AnalysisContext, doc *model.CommentGroup, maxLen int, ignoreRegexps []*regexp.Regexp) {
	if doc.DisabledRules.All || doc.DisabledRules.Rules.Has(maxLenRule) {
		return
	}

	linkDefsMap := make(map[string]struct{}, len(doc.Parsed.Links))
	for _, linkDef := range doc.Parsed.Links {
		linkDefLine := fmt.Sprintf("[%s]: %s", linkDef.Text, linkDef.URL)
		linkDefsMap[linkDefLine] = struct{}{}
	}

	nonCodeBlocks := make([]gdc.Block, 0, len(doc.Parsed.Content))
	for _, b := range doc.Parsed.Content {
		if _, ok := b.(*gdc.Code); ok {
			continue
		}
		nonCodeBlocks = append(nonCodeBlocks, b)
	}
	strippedCodeAndLinks := &gdc.Doc{
		Content: nonCodeBlocks,
	}
	text := string((&gdc.Printer{}).Comment(strippedCodeAndLinks))
	linesIter := strings.SplitSeq(removeCarriageReturn(text), "\n")

	cgl := doc.CG.List
	used := make([]bool, len(cgl))

	for l := range linesIter {
		lineLen := utf8.RuneCountInString(l)
		if lineLen <= maxLen {
			continue
		}
		if shouldIgnoreLine(l, ignoreRegexps) {
			continue
		}

		foundAt := -1
		for i, c := range cgl {
			if !used[i] && c.Text == "// "+l {
				foundAt = i
				break
			}
		}

		var rng analysis.Range
		if foundAt != -1 {
			rng = cgl[foundAt]

			used[foundAt] = true
		} else {
			rng = &doc.CG
		}

		actx.Pass.ReportRangef(rng, "godoc line is too long (%d > %d)", lineLen, maxLen)
	}
}

func shouldIgnoreLine(line string, ignoreRegexps []*regexp.Regexp) bool {
	for _, re := range ignoreRegexps {
		if re.MatchString(line) {
			return true
		}
	}
	return false
}

func removeCarriageReturn(s string) string {
	return strings.ReplaceAll(s, "\r", "")
}

// Package taint holds the taint analysis of the gosec port.
package taint

import (
	"fmt"
	"go/token"
	"strconv"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/buildssa"
	"golang.org/x/tools/go/ssa"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/ssautil"
)

// RuleInfo is the id, the message and the severity of a taint rule.
// RuleInfo is the id, the message and the severity of a taint rule.
type RuleInfo struct {
	ID          string
	Description string
	Severity    string
}

// NewGosecAnalyzer returns the analyzer that reports, for rule, the sinks config's sources reach.
func NewGosecAnalyzer(rule *RuleInfo, config *Config) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name:     rule.ID,
		Doc:      rule.Description,
		Run:      makeAnalyzerRunner(rule, config),
		Requires: []*analysis.Analyzer{buildssa.Analyzer},
	}
}

func makeAnalyzerRunner(rule *RuleInfo, config *Config) func(*analysis.Pass) (interface{}, error) {
	return func(pass *analysis.Pass) (interface{}, error) {

		ssaResult, err := ssautil.GetSSAResult(pass)
		if err != nil {
			return nil, fmt.Errorf("taint analysis %s: failed to get SSA result: %w", rule.ID, err)
		}

		var srcFuncs []*ssa.Function
		for _, fn := range ssaResult.SSA.SrcFuncs {
			if fn != nil {
				srcFuncs = append(srcFuncs, fn)
			}
		}

		if len(srcFuncs) == 0 {
			return nil, nil
		}

		analyzer := New(config)
		if ssaResult.Shared != nil {
			analyzer.loadGraph = ssaResult.Shared.CallGraph
		}
		results := analyzer.Analyze(srcFuncs[0].Prog, srcFuncs)

		var issues []*issue.Issue
		for _, result := range results {

			var severity issue.Score
			switch rule.Severity {
			case "LOW":
				severity = issue.Low
			case "MEDIUM":
				severity = issue.Medium
			case "HIGH":
				severity = issue.High
			case "CRITICAL":
				severity = issue.High
			default:
				severity = issue.Medium
			}

			newIssue := newIssue(
				rule.ID,
				rule.Description,
				pass.Fset,
				result.SinkPos,
				severity,
				issue.High,
			)

			issues = append(issues, newIssue)

			pass.Reportf(result.SinkPos, "%s: %s", rule.ID, rule.Description)
		}

		if len(issues) > 0 {
			return issues, nil
		}
		return nil, nil
	}
}

func newIssue(analyzerID string, desc string, fileSet *token.FileSet,
	pos token.Pos, severity, confidence issue.Score,
) *issue.Issue {
	file := fileSet.File(pos)
	if file == nil {
		return &issue.Issue{}
	}
	line := file.Line(pos)
	col := file.Position(pos).Column

	return &issue.Issue{
		RuleID:     analyzerID,
		Pos:        pos,
		File:       file.Name(),
		Line:       strconv.Itoa(line),
		Col:        strconv.Itoa(col),
		Severity:   severity,
		Confidence: confidence,
		What:       desc,
	}
}

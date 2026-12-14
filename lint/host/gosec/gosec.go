// Package gosec hosts gosec under golangci-lint's gosec name, settings and wording.
package gosec

import (
	"cmp"
	"fmt"
	"go/token"
	"log/slog"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/buildssa"
	"golang.org/x/tools/go/packages"

	"github.com/versatile-sh/vxc/lint/host/internal/shared"
	"github.com/versatile-sh/vxc/lint/host/internal/upstream/securego/gosec"
	"github.com/versatile-sh/vxc/lint/host/internal/upstream/securego/gosec/analyzers"
	"github.com/versatile-sh/vxc/lint/host/internal/upstream/securego/gosec/issue"
	"github.com/versatile-sh/vxc/lint/host/internal/upstream/securego/gosec/rules"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Linter builds the hosted gosec from its golangci-lint settings.
func Linter(s typedapi.GosecSettings) (*analysis.Analyzer, error) {
	minSev, minConf := gosecScore("severity", s.Severity), gosecScore("confidence", s.Confidence)
	if s.Concurrency < 0 {
		return nil, fmt.Errorf("concurrency %d is negative", s.Concurrency)
	}
	conf, err := gosecConfig(s.Config)
	if err != nil {
		return nil, err
	}
	includes, excludes := gosecIDs(s.Includes), gosecIDs(s.Excludes)
	ruleBuilders, ruleOff := rules.Generate(false, gosecFilters(includes, excludes, rules.NewRuleFilter)...).RulesInfo()
	ssaDefs, ssaOff := analyzers.Generate(false, gosecFilters(includes, excludes, analyzers.NewAnalyzerFilter)...).AnalyzersInfo()
	logger := slog.NewLogLogger(slog.DiscardHandler, slog.LevelError)
	return &analysis.Analyzer{
		Name:       "gosec",
		Doc:        "reports security problems, with golangci-lint's gosec settings and wording",
		Requires:   []*analysis.Analyzer{buildssa.Analyzer},
		ResultType: reflect.TypeFor[struct{}](),
		Run: func(pass *analysis.Pass) (any, error) {
			g := gosec.NewAnalyzer(conf, true, false, false, 1, logger)
			g.LoadRules(ruleBuilders, ruleOff)
			g.LoadAnalyzers(ssaDefs, ssaOff)
			pkg := &packages.Package{
				Name:       pass.Pkg.Name(),
				PkgPath:    pass.Pkg.Path(),
				Fset:       pass.Fset,
				Syntax:     pass.Files,
				Types:      pass.Pkg,
				TypesInfo:  pass.TypesInfo,
				TypesSizes: pass.TypesSizes,
			}
			files := shared.Files(pass)
			for _, f := range pass.Files {
				pkg.CompiledGoFiles = append(pkg.CompiledGoFiles, pass.Fset.File(f.Pos()).Name())
			}
			g.CheckRules(pkg)
			if r, ok := pass.ResultOf[buildssa.Analyzer].(*buildssa.SSA); ok && r != nil {
				g.CheckAnalyzersWithSSA(pkg, r)
			}
			issues, _, _ := g.Report()
			slices.SortStableFunc(issues, compareIssues)
			for _, i := range issues {
				if i.Severity < minSev || i.Confidence < minConf {
					continue
				}
				if pos := gosecPos(files[i.File], i); pos.IsValid() {
					d := analysis.Diagnostic{Pos: pos, Message: i.RuleID + ": " + i.What}
					var from, to int
					if n, err := fmt.Sscanf(i.Line, "%d-%d", &from, &to); err == nil && n == 2 {
						d.Category = typedapi.LinesCategory(to, false)
					}
					pass.Report(d)
				}
			}
			return struct{}{}, nil
		},
	}, nil
}

func compareIssues(a, b *issue.Issue) int {
	return cmp.Or(strings.Compare(a.File, b.File), strings.Compare(a.Line, b.Line), strings.Compare(a.Col, b.Col), strings.Compare(a.RuleID, b.RuleID))
}

func gosecScore(key, v string) issue.Score {
	switch strings.ToLower(v) {
	case "", "low":
		return issue.Low
	case "medium":
		return issue.Medium
	case "high":
		return issue.High
	}
	fmt.Fprintf(shared.Warnings, "gosec: The provided %s '%s' is invalid, use low instead. Valid options: low, medium, high\n", key, v)
	return issue.Low
}

func gosecConfig(m map[string]any) (gosec.Config, error) {
	conf := gosec.NewConfig()
	for k, v := range m {
		if strings.EqualFold(k, gosec.Globals) {
			g, ok := v.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("config.global is a %T, not a mapping", v)
			}
			for gk, gv := range g {
				if strings.EqualFold(gk, string(gosec.Nosec)) && fmt.Sprint(gv) == "false" {
					continue
				}
				conf.SetGlobal(gosec.GlobalOption(strings.ToLower(gk)), fmt.Sprintf("%v", gv))
			}
			continue
		}
		conf.Set(strings.ToUpper(k), v)
	}
	return conf, gosecCheckRules(conf)
}

func gosecIDs(ids []string) []string {
	return slices.Clone(ids)
}

func gosecFilters[T any](includes, excludes []string, filter func(bool, ...string) T) []T {
	var out []T
	if len(includes) > 0 {
		out = append(out, filter(false, includes...))
	}
	if len(excludes) > 0 {
		out = append(out, filter(true, excludes...))
	}
	return out
}

func gosecPos(tf *token.File, i *issue.Issue) token.Pos {
	if tf == nil || !i.Pos.IsValid() || int(i.Pos) < tf.Base() || int(i.Pos) > tf.Base()+tf.Size() {
		return token.NoPos
	}
	return i.Pos
}

func gosecCheckRules(conf map[string]any) error {
	for _, id := range []string{"G101", "G111"} {
		v, ok := conf[id]
		if !ok {
			continue
		}
		m, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("config.%s is a %T, not a mapping", id, v)
		}
		if p, ok := m["pattern"].(string); ok {
			if _, err := regexp.Compile(p); err != nil {
				return fmt.Errorf("config.%s.pattern: %w", id, err)
			}
		}
	}
	if m, ok := conf["G117"].(map[string]any); ok {
		if p, ok := m["pattern"].(string); ok && p != "" {
			if _, err := regexp.Compile(p); err != nil {
				return fmt.Errorf("config.G117.pattern: %w", err)
			}
		}
	}
	return nil
}

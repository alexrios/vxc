package gosec

import (
	"cmp"
	"fmt"
	"go/token"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/buildssa"

	"github.com/versatile-sh/vxc/lint/rule"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/analyzers"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/core"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/rules"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer reports what the hosted gosec reports with golangci-lint's default settings.
var Analyzer = mustNew()

func mustNew() *analysis.Analyzer {
	a, err := New(typedapi.GosecSettings{})
	if err != nil {
		panic(err)
	}
	return a
}

// UseEnviron selects GOSECGOVERSION for the next analysis and returns its cache key.
// Call it between runs, while no package is being analyzed.
func UseEnviron(environ []string) string { return core.UseEnviron(environ) }

// Configure builds the analyzer from a linters.settings.gosec entry.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.GosecSettings]("gosec", m)
	if err != nil {
		return nil, err
	}
	a, err := New(s)
	if err != nil {
		return nil, fmt.Errorf("gosec settings: %w", err)
	}
	return a, nil
}

// New returns the analyzer for the given settings, or an error for a negative concurrency or a config.global that is
// not a mapping.
func New(s typedapi.GosecSettings) (*analysis.Analyzer, error) {
	minSev, minConf := score("severity", s.Severity), score("confidence", s.Confidence)
	if s.Concurrency < 0 {
		return nil, fmt.Errorf("concurrency %d is negative", s.Concurrency)
	}
	conf, err := config(s.Config)
	if err != nil {
		return nil, err
	}
	return newAnalyzer(conf, ids(s.Includes), ids(s.Excludes), minSev, minConf), nil
}

func newAnalyzer(conf core.Config, includes, excludes []string, minSev, minConf issue.Score) *analysis.Analyzer {
	checker := sync.OnceValue(func() *core.Analyzer {
		fs := filters(includes, excludes)
		return core.NewAnalyzer(conf, rules.Generate(fs...), analyzers.Generate(fs...))
	})
	return rule.Typed{
		Name:     "gosec",
		Doc:      "reports security problems, with golangci-lint's gosec settings and wording",
		Requires: []*analysis.Analyzer{buildssa.Analyzer},
		Run: func(p *rule.Pass) error {
			pass := p.Analysis()
			pkg := core.Package{Fset: pass.Fset, Files: pass.Files, Types: pass.Pkg, Info: pass.TypesInfo, Sizes: pass.TypesSizes}
			if r, ok := pass.ResultOf[buildssa.Analyzer].(*buildssa.SSA); ok {
				pkg.SSA = r
			}
			issues := checker().Check(pkg)
			slices.SortStableFunc(issues, compareIssues)
			files := map[string]*token.File{}
			for _, f := range pass.Files {
				tf := pass.Fset.File(f.Pos())
				files[tf.Name()] = tf
			}
			for _, i := range issues {
				if i.Severity < minSev || i.Confidence < minConf {
					continue
				}
				if pos := position(files[i.File], i); pos.IsValid() {
					d := rule.Diagnostic{Pos: pos, Message: i.RuleID + ": " + i.What}
					var from, to int
					if n, err := fmt.Sscanf(i.Line, "%d-%d", &from, &to); err == nil && n == 2 {
						d.Category = typedapi.LinesCategory(to, false)
					}
					p.Report(d)
				}
			}
			return nil
		},
	}.Analyzer()
}

func compareIssues(a, b *issue.Issue) int {
	return cmp.Or(strings.Compare(a.File, b.File), strings.Compare(a.Line, b.Line), strings.Compare(a.Col, b.Col), strings.Compare(a.RuleID, b.RuleID))
}

func score(key, v string) issue.Score {
	switch strings.ToLower(v) {
	case "", "low":
		return issue.Low
	case "medium":
		return issue.Medium
	case "high":
		return issue.High
	}
	fmt.Fprintf(os.Stderr, "gosec: The provided %s '%s' is invalid, use low instead. Valid options: low, medium, high\n", key, v)
	return issue.Low
}

func config(m map[string]any) (core.Config, error) {
	conf := core.NewConfig()
	for k, v := range m {
		if strings.EqualFold(k, core.Globals) {
			g, ok := v.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("config.global is a %T, not a mapping", v)
			}
			for gk, gv := range g {
				if strings.EqualFold(gk, string(core.Nosec)) && fmt.Sprint(gv) == "false" {
					continue
				}
				conf.SetGlobal(core.GlobalOption(strings.ToLower(gk)), fmt.Sprintf("%v", gv))
			}
			continue
		}
		conf.Set(strings.ToUpper(k), v)
	}
	return conf, checkRules(conf)
}

func ids(in []string) []string {
	return slices.Clone(in)
}

func filters(includes, excludes []string) []func(string) bool {
	var out []func(string) bool
	if len(includes) > 0 {
		out = append(out, filter(false, includes))
	}
	if len(excludes) > 0 {
		out = append(out, filter(true, excludes))
	}
	return out
}

func filter(action bool, ids []string) func(string) bool {
	listed := map[string]bool{}
	for _, id := range ids {
		listed[id] = true
	}
	return func(id string) bool {
		if listed[id] {
			return action
		}
		return !action
	}
}

func position(tf *token.File, i *issue.Issue) token.Pos {
	if tf == nil || !i.Pos.IsValid() || int(i.Pos) < tf.Base() || int(i.Pos) > tf.Base()+tf.Size() {
		return token.NoPos
	}
	return i.Pos
}

func checkRules(conf map[string]any) error {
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

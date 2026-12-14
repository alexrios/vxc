// Package revive hosts revive under golangci-lint's revive name, settings and wording.
package revive

import (
	"errors"
	"fmt"
	"go/build"
	"go/types"
	"maps"
	"math"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/host/internal/shared"
	"github.com/versatile-sh/vxc/lint/host/revive/internal/revive/config"
	"github.com/versatile-sh/vxc/lint/host/revive/internal/revive/lint"
	goversion "github.com/versatile-sh/vxc/lint/internal/goversion"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/position"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

// RuleNames returns the name of every revive rule the host can run, in revive order.
func RuleNames() []string {
	all := config.AllRules()
	names := make([]string, len(all))
	for i, r := range all {
		names[i] = r.Name()
	}
	return names
}

type reviveRun struct {
	config lint.Config
	rules  []lint.Rule
	max    int
}

// Linter builds the hosted revive from its golangci-lint settings.
func Linter(s typedapi.ReviveSettings) (*analysis.Analyzer, error) {
	r, err := reviveSetup(s)
	if err != nil {
		return nil, err
	}
	return &analysis.Analyzer{
		Name:       "revive",
		Doc:        "runs revive's rules, with golangci-lint's revive settings and wording",
		ResultType: reflect.TypeFor[struct{}](),
		Run:        r.run,
	}, nil
}

var needsTypes = map[string]bool{
	"atomic": true, "context-keys-type": true, "epoch-naming": true, "string-of-int": true, "time-equal": true,
	"time-naming": true, "unexported-return": true, "unhandled-error": true,
}

func reviveSetup(s typedapi.ReviveSettings) (*reviveRun, error) {
	target := s.Go
	s.Go = ""
	if s.Confidence != nil && *s.Confidence == 0 {
		s.Confidence = nil
	}
	if s.EnableAllRules && s.EnableDefaultRules {
		return nil, errors.New("enable-all-rules and enable-default-rules cannot be combined")
	}
	c := lint.Config{
		Confidence: config.DefaultConfidence,
		Severity:   lint.Severity(s.Severity),
		Rules:      lint.RulesConfig{},
		Directives: lint.DirectivesConfig{},
	}
	if target != "" {
		v, err := goversion.NewVersion(target)
		if err != nil {
			return nil, err
		}
		c.GoVersion = v
	}
	if s.Confidence != nil {
		c.Confidence = *s.Confidence
	}
	if c.Severity == "" {
		c.Severity = lint.SeverityWarning
	}
	for _, d := range s.Directives {
		c.Directives[d.Name] = lint.DirectiveConfig{Severity: lint.Severity(d.Severity)}
	}
	for _, r := range s.Rules {
		if r.Name == "" {
			return nil, errors.New("a rule needs a name")
		}
		args, ok := reviveArgs(r.Arguments).([]any)
		if !ok {
			args = nil
		}
		c.Rules[r.Name] = lint.RuleConfig{Arguments: args, Severity: lint.Severity(r.Severity), Disabled: r.Disabled, Exclude: r.Exclude}
	}
	switch {
	case s.EnableAllRules:
		c.EnableAllRules = true
	case s.EnableDefaultRules || reflect.ValueOf(s).IsZero():
		c.EnableDefaultRules = true
	}
	config.Normalize(&c)
	for k, rc := range c.Rules {
		if err := rc.Initialize(); err != nil {
			return nil, fmt.Errorf("rule %s: %w", k, err)
		}
		c.Rules[k] = rc
	}
	rules, err := reviveRules(c)
	if err != nil {
		return nil, err
	}
	return &reviveRun{config: c, rules: rules, max: s.MaxOpenFiles}, nil
}

func reviveRules(c lint.Config) ([]lint.Rule, error) {
	known := map[string]lint.Rule{}
	for _, r := range config.AllRules() {
		known[r.Name()] = r
	}
	var out []lint.Rule
	for _, name := range slices.Sorted(maps.Keys(c.Rules)) {
		rc := c.Rules[name]
		proto, ok := known[name]
		if !ok && name == "imports-blacklist" {
			proto, ok = known["imports-blocklist"]
		}
		if !ok {
			return nil, fmt.Errorf("cannot find rule: %s", name)
		}
		if rc.Disabled {
			continue
		}
		r := reflect.New(reflect.TypeOf(proto).Elem()).Interface().(lint.Rule)
		if cr, ok := r.(lint.ConfigurableRule); ok {
			if err := cr.Configure(rc.Arguments); err != nil {
				return nil, fmt.Errorf("cannot configure rule: %q: %w", name, err)
			}
		}
		out = append(out, r)
	}
	return out, nil
}

func reviveArgs(v any) any {
	switch x := v.(type) {
	case float64:
		if x == math.Trunc(x) && math.Abs(x) < 1<<53 {
			return int64(x)
		}
		return x
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = reviveArgs(e)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = reviveArgs(e)
		}
		return out
	}
	return v
}

func (r *reviveRun) run(pass *analysis.Pass) (any, error) {
	units := position.Units(pass, shared.Workdir)
	var names []string
	absOf := map[string]string{}
	for _, u := range units {
		rel := shared.RelativeToWorkdir(u.Name)
		names = append(names, rel)
		absOf[rel] = u.Name
	}
	if len(names) == 0 {
		return struct{}{}, nil
	}
	c := r.config
	if v := pass.Pkg.GoVersion(); c.GoVersion == nil && v != "" {
		if gv, err := goversion.NewVersion(strings.TrimPrefix(v, "go")); err == nil {
			c.GoVersion = gv
		}
	}
	if c.GoVersion == nil && pass.Module != nil && pass.Module.GoVersion != "" {
		if gv, err := goversion.NewVersion(pass.Module.GoVersion); err == nil {
			c.GoVersion = gv
		}
	}
	if c.GoVersion == nil {
		c.GoVersion = goversion.Must(goversion.NewVersion("1.0"))
	}
	read := func(p string) ([]byte, error) {
		if a, ok := absOf[p]; ok {
			p = a
		}
		return pass.ReadFile(p)
	}
	rel, err := filepath.Rel(filepath.Join(build.Default.GOROOT, "src"), units[0].File.Name())
	l := lint.New(read, r.max).WithImporter(passImporter{pkg: pass.Pkg, standard: err == nil && filepath.IsLocal(rel)})
	failures, err := l.Lint([][]string{names}, r.rules, c)
	if err != nil {
		return nil, err
	}
	var internal error
	typed := pass.TypesInfo != nil && pass.Pkg != nil
	noTypes := !typed
	for f := range failures {
		if f.IsInternal() {
			internal = errors.New(f.Failure)
			continue
		}
		if noTypes && needsTypes[f.RuleName] {
			continue
		}
		position.Report(pass, units, f.Position.Start, f.Position.End, f.RuleName, f.Failure, f.ReplacementLine)
	}
	if internal != nil {
		return nil, internal
	}
	return struct{}{}, nil
}

type passImporter struct {
	pkg      *types.Package
	standard bool
}

func (p passImporter) Import(path string) (*types.Package, error) {
	if p.pkg != nil && (isStdPath(path, p.pkg.Path()) || p.standard && p.pkg.Path() != path+"_test") {
		for _, imp := range p.pkg.Imports() {
			if imp.Path() == path {
				return imp, nil
			}
		}
	}
	return nil, fmt.Errorf("%s: not a standard-library import of the analyzed package", path)
}

func isStdPath(path, own string) bool {
	root, _, _ := strings.Cut(path, "/")
	ownRoot, _, _ := strings.Cut(own, "/")
	return !strings.Contains(root, ".") && root != ownRoot
}

// Plan is the revive run that golangci-lint settings resolve to: what a native port needs to answer the same.
type Plan struct {
	Confidence            float64
	IgnoreGeneratedHeader bool
	Directives            map[string]bool
	Rules                 []PlanRule
}

// PlanRule is an enabled rule with the arguments and file exclusions its run uses.
type PlanRule struct {
	Name        string
	Arguments   []any
	MustExclude func(name string) bool
}

// Resolve validates settings as Linter does and returns the run they describe, rules in name order.
func Resolve(s typedapi.ReviveSettings) (*Plan, error) {
	r, err := reviveSetup(s)
	if err != nil {
		return nil, err
	}
	p := &Plan{Confidence: r.config.Confidence, IgnoreGeneratedHeader: r.config.IgnoreGeneratedHeader, Directives: map[string]bool{}}
	for name := range r.config.Directives {
		p.Directives[name] = true
	}
	for _, name := range slices.Sorted(maps.Keys(r.config.Rules)) {
		rc := r.config.Rules[name]
		if rc.Disabled {
			continue
		}
		rule := r.rules[len(p.Rules)]
		filter := r.config.Rules[rule.Name()]
		p.Rules = append(p.Rules, PlanRule{Name: rule.Name(), Arguments: rc.Arguments, MustExclude: filter.MustExclude})
	}
	return p, nil
}

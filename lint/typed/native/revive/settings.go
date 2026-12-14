package revive

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"

	goversion "github.com/versatile-sh/vxc/lint/internal/goversion"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/rules"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

func needsTypes(rule string) bool {
	switch rule {
	case "atomic", "context-keys-type", "epoch-naming", "string-of-int", "time-equal", "time-naming", "unexported-return", "unhandled-error":
		return true
	}
	return false
}

func defaults() []string {
	return []string{
		"var-declaration",
		"package-comments",
		"dot-imports",
		"blank-imports",
		"exported",
		"var-naming",
		"indent-error-flow",
		"range",
		"errorf",
		"error-naming",
		"error-strings",
		"receiver-naming",
		"increment-decrement",
		"error-return",
		"unexported-return",
		"time-naming",
		"context-keys-type",
		"context-as-argument",
		"empty-block",
		"superfluous-else",
		"unused-parameter",
		"unreachable-code",
		"redefines-builtin-id",
	}
}

func setup(s typedapi.ReviveSettings, workdir string) (*run, error) {
	r := &run{target: s.Go, workdir: workdir, config: lint.Config{Confidence: 0.8, Directives: map[string]bool{}}}
	s.Go = ""
	if s.Confidence != nil && *s.Confidence == 0 {
		s.Confidence = nil
	}
	if s.EnableAllRules && s.EnableDefaultRules {
		return nil, errors.New("enable-all-rules and enable-default-rules cannot be combined")
	}
	if r.target != "" {
		if _, err := goversion.NewVersion(r.target); err != nil {
			return nil, err
		}
	}
	if s.Confidence != nil {
		r.config.Confidence = *s.Confidence
	}
	for _, d := range s.Directives {
		r.config.Directives[d.Name] = true
	}
	configured := map[string]typedapi.ReviveRule{}
	var names []string
	switch {
	case s.EnableAllRules:
		names = rules.Names()
	case s.EnableDefaultRules || s.MaxOpenFiles == 0 && s.ErrorCode == 0 && s.WarningCode == 0 && s.Severity == "" &&
		s.Directives == nil && s.Confidence == nil && s.Rules == nil:
		names = defaults()
	}
	for _, name := range names {
		configured[name] = typedapi.ReviveRule{Name: name}
	}
	for _, rc := range s.Rules {
		if rc.Name == "" {
			return nil, errors.New("a rule needs a name")
		}
		configured[rc.Name] = rc
	}
	filters := map[string]func(string) bool{}
	for name, rc := range configured {
		filter, err := exclusions(rc.Exclude)
		if err != nil {
			return nil, fmt.Errorf("rule %s: %w", name, err)
		}
		filters[name] = filter
	}
	for _, name := range slices.Sorted(maps.Keys(configured)) {
		rc := configured[name]
		if name == "imports-blacklist" {
			name = "imports-blocklist"
		}
		rule, ok := rules.New(name)
		if !ok {
			return nil, fmt.Errorf("cannot find rule: %s", rc.Name)
		}
		if rc.Disabled {
			continue
		}
		args := reviveArgs(rc.Arguments).([]any)
		if c, ok := rule.(lint.ConfigurableRule); ok {
			if err := c.Configure(args); err != nil {
				return nil, fmt.Errorf("cannot configure rule: %q: %w", rc.Name, err)
			}
		}
		r.entries = append(r.entries, lint.Entry{Rule: rule, Arguments: args, MustExclude: filters[name]})
	}
	return r, nil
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

// Package iface ports the golangci-lint iface linter: the identical, opaque, unexported, unused and unusedmethod
// analyzers, run in the order enabled and reported under the linter name.
package iface

import (
	"fmt"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"

	"github.com/versatile-sh/vxc/lint/typed/native/iface/identical"
	"github.com/versatile-sh/vxc/lint/typed/native/iface/opaque"
	"github.com/versatile-sh/vxc/lint/typed/native/iface/unexported"
	"github.com/versatile-sh/vxc/lint/typed/native/iface/unused"
	"github.com/versatile-sh/vxc/lint/typed/native/iface/unusedmethod"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer is the iface analyzer with the default settings: the identical analyzer alone.
var Analyzer, _ = New(typedapi.IfaceSettings{Enable: []string{"identical"}})

// New builds the iface analyzer for the enabled analyzers and their exclude settings.
func New(s typedapi.IfaceSettings) (*analysis.Analyzer, error) {
	subs := make([]*analysis.Analyzer, 0, len(s.Enable))
	for _, name := range s.Enable {
		a, err := sub(name, s.Flags[name]["exclude"])
		if err != nil {
			return nil, err
		}
		subs = append(subs, a)
	}
	return &analysis.Analyzer{
		Name:     "iface",
		Doc:      "reports interface pollution, with golangci-lint's iface analyzers, settings and wording",
		Requires: []*analysis.Analyzer{inspect.Analyzer},
		Run: func(pass *analysis.Pass) (any, error) {
			for _, a := range subs {
				p := *pass
				p.Analyzer = a
				p.Report = func(d analysis.Diagnostic) {
					d.Message = a.Name + ": " + d.Message
					pass.Report(d)
				}
				if _, err := a.Run(&p); err != nil {
					return nil, err
				}
			}
			return nil, nil
		},
	}, nil
}

func sub(name, exclude string) (*analysis.Analyzer, error) {
	switch name {
	case "identical":
		return identical.New(), nil
	case "opaque":
		return opaque.New(), nil
	case "unexported":
		return unexported.New(), nil
	case "unused":
		return unused.New(exclude), nil
	case "unusedmethod":
		return unusedmethod.New(exclude), nil
	}
	return nil, fmt.Errorf("iface: unknown analyzer %q", name)
}

// Configure builds the analyzer from a linters.settings.iface entry.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeIface(m)
	if err != nil {
		return nil, err
	}
	return New(s)
}

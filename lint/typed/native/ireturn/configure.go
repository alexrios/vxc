package ireturn

import (
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer is ireturn with its default allow and reject lists.
var Analyzer = mustNew(typedapi.IreturnSettings{})

func mustNew(s typedapi.IreturnSettings) *analysis.Analyzer {
	a, err := New(s)
	if err != nil {
		panic(err)
	}
	return a
}

// New returns the analyzer with the allow and reject lists of the settings, or the error golangci-lint gives for them.
func New(s typedapi.IreturnSettings) (*analysis.Analyzer, error) {
	a := NewAnalyzer()
	for k, v := range map[string][]string{"allow": s.Allow, "reject": s.Reject} {
		if len(v) == 0 {
			continue
		}
		if err := a.Flags.Set(k, strings.Join(v, ",")); err != nil {
			return nil, err
		}
	}
	return a, nil
}

// Configure builds the analyzer from a linters.settings.ireturn entry.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.IreturnSettings]("ireturn", m)
	if err != nil {
		return nil, err
	}
	return New(s)
}

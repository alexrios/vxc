// Package tagalign is the tagalign linter of github.com/4meepo/tagalign, owned by vxc and registered as the hosted tagalign.
package tagalign

import (
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer is tagalign with golangci-lint's default settings.
var Analyzer = New(typedapi.TagalignSettings{})

// New returns the analyzer for the settings, built the way the hosted tagalign is.
func New(s typedapi.TagalignSettings) *analysis.Analyzer {
	sorted := s.Sort.Or(true)
	opts := []Option{WithAlign(s.Align.Or(true))}
	if sorted || len(s.Order) > 0 {
		opts = append(opts, WithSort(s.Order...))
	}
	if sorted && bool(s.Strict) {
		opts = append(opts, WithStrictStyle())
	}
	return NewAnalyzer(opts...)
}

// Configure builds the analyzer from a linters.settings.tagalign entry.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.TagalignSettings]("tagalign", m)
	if err != nil {
		return nil, err
	}
	return New(s), nil
}

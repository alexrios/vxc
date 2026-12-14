package prealloc

import (
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer is prealloc with golangci-lint's default settings.
var Analyzer = New(typedapi.PreallocSettings{})

// New returns the analyzer with the simple, range-loops and for-loops settings of golangci-lint.
func New(s typedapi.PreallocSettings) *analysis.Analyzer {
	simple, ranges := or(s.Simple, true), or(s.RangeLoops, true)
	return &analysis.Analyzer{
		Name: "prealloc",
		Doc:  "Find slice declarations that could potentially be preallocated",
		Run: func(pass *analysis.Pass) (any, error) {
			Check(pass, simple, ranges, s.ForLoops)
			return nil, nil
		},
	}
}

// Configure builds the analyzer from a linters.settings.prealloc entry.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.PreallocSettings]("prealloc", m)
	if err != nil {
		return nil, err
	}
	return New(s), nil
}

func or(b *bool, def bool) bool {
	if b == nil {
		return def
	}
	return *b
}

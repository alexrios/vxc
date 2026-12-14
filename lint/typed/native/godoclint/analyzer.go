// Package godoclint is the godoclint linter of github.com/godoc-lint/godoc-lint, owned by vxc and registered as the hosted godoclint.
package godoclint

import (
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/compose"
	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/config"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer is godoclint with the default configuration.
var Analyzer = mustNew(typedapi.GodoclintSettings{})

func mustNew(s typedapi.GodoclintSettings) *analysis.Analyzer {
	a, err := New(s)
	if err != nil {
		panic(err)
	}
	return a
}

// New returns the analyzer for the settings, built the way the hosted godoclint is.
func New(s typedapi.GodoclintSettings) (*analysis.Analyzer, error) {
	if err := s.Check(); err != nil {
		return nil, err
	}
	yes := true
	pc := &config.PlainConfig{
		Enable:  s.Enable,
		Disable: s.Disable,
		Options: &config.PlainRuleOptions{
			SinglePkgDocIncludeTests:         &yes,
			MaxLenIncludeTests:               &yes,
			RequireDocIncludeTests:           &yes,
			RequireStdlibDoclinkIncludeTests: &yes,
			NoUnusedLinkIncludeTests:         &yes,
			MaxLenLength:                     s.Options.MaxLen.Length,
			MaxLenIgnorePatterns:             []string{`^\+kubebuilder:`},
			RequireDocIgnoreExported:         s.Options.RequireDoc.IgnoreExported,
			RequireDocIgnoreUnexported:       s.Options.RequireDoc.IgnoreUnexported,
			StartWithNameIncludeUnexported:   s.Options.StartWithName.IncludeUnexported,
		},
	}
	if s.Default != "" {
		pc.Default = &s.Default
	}
	c := compose.Compose(compose.CompositionConfig{BaseDir: "/", BaseDirPlainConfig: pc})
	return c.Analyzer.GetAnalyzer(), nil
}

// Configure builds the analyzer from a linters.settings.godoclint entry.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.GodoclintSettings]("godoclint", m)
	if err != nil {
		return nil, err
	}
	return New(s)
}

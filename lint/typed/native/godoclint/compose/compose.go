// Package compose provides composition of the linter components.
package compose

import (
	"os"

	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/analysis"
	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/check"
	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/config"
	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/inspect"
	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/model"
)

// Composition holds the composed components of the linter.
type Composition struct {
	Registry      model.Registry
	ConfigBuilder model.ConfigBuilder
	Inspector     model.Inspector
	Analyzer      model.Analyzer
}

// CompositionConfig holds the configuration for composing the linter.
type CompositionConfig struct {
	BaseDir  string
	ExitFunc func(int, error)

	BaseDirPlainConfig *config.PlainConfig
}

// Compose composes the linter components based on the given configuration.
func Compose(c CompositionConfig) *Composition {
	if c.BaseDir == "" {
		c.BaseDir, _ = os.Getwd()
	}

	reg := check.NewPopulatedRegistry()
	cb := config.NewConfigBuilder(c.BaseDir).WithBaseDirPlainConfig(c.BaseDirPlainConfig)
	ocb := config.NewOnceConfigBuilder(cb)
	inspector := inspect.NewInspector(ocb, c.ExitFunc)
	analyzer := analysis.NewAnalyzer(c.BaseDir, ocb, reg, inspector, c.ExitFunc)

	return &Composition{
		Registry:      reg,
		ConfigBuilder: cb,
		Inspector:     inspector,
		Analyzer:      analyzer,
	}
}

// Package ginkgolinter is the ginkgolinter of github.com/nunnatsa/ginkgolinter as vxc code.
package ginkgolinter

import (
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/config"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/linter"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

const linterName = "ginkgolinter"

// Analyzer is the ginkgolinter analyzer.
var Analyzer = native(typedapi.GinkgolinterSettings{})

// Configure builds the analyzer for the settings.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.GinkgolinterSettings](linterName, m)
	if err != nil {
		return nil, err
	}
	return native(s), nil
}

func native(s typedapi.GinkgolinterSettings) *analysis.Analyzer {
	cfg := config.Config{
		SuppressLen:               s.SuppressLen,
		SuppressNil:               s.SuppressNil,
		SuppressErr:               s.SuppressErr,
		SuppressCompare:           s.SuppressCompare,
		SuppressAsync:             s.SuppressAsync,
		SuppressTypeCompare:       s.SuppressTypeCompare,
		ForbidFocus:               s.ForbidFocus,
		AllowHaveLen0:             s.AllowHaveLenZero,
		ForceExpectTo:             s.ForceExpectTo,
		ValidateAsyncIntervals:    s.ValidateAsyncIntervals,
		ForbidSpecPollution:       s.ForbidSpecPollution,
		ForceSucceedForFuncs:      s.ForceSucceed,
		ForceAssertionDescription: s.ForceAssertionDescription,
		ForeToNot:                 s.ForceToNot,
	}
	return &analysis.Analyzer{
		Name: linterName,
		Doc:  doc,
		Run:  linter.NewGinkgoLinter(&cfg).Run,
	}
}

//go:build exhaustive

package irdump_test

import (
	upir "github.com/versatile-sh/vxc/tools/staticcheck/go/ir"
	"golang.org/x/tools/go/analysis"

	vxir "github.com/versatile-sh/vxc/lint/typed/native/ir"
)

func init() {
	irModes = append(irModes, irMode{name: "sanity", build: func(pass *analysis.Pass) []*vxir.Function {
		return built(pass, vxir.GlobalDebug|vxir.LazyImports|vxir.SanityCheckFunctions, true)
	}, upstream: func(pass *analysis.Pass) []*upir.Function {
		return builtUpstream(pass, upir.GlobalDebug|upir.LazyImports|upir.SanityCheckFunctions, nil)
	}})
}

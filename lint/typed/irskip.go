package typed

import (
	"go/types"
	"slices"
	"sync"

	"golang.org/x/tools/go/analysis"

	vxcnilness "github.com/versatile-sh/vxc/lint/typed/native/facts/nilness"
	vxcpurity "github.com/versatile-sh/vxc/lint/typed/native/facts/purity"
	vxcir "github.com/versatile-sh/vxc/lint/typed/native/ir"
	vxcbuildir "github.com/versatile-sh/vxc/lint/typed/native/ir/buildir"
	vxcsa5012 "github.com/versatile-sh/vxc/lint/typed/native/sa5012"
)

var (
	irFactOnly = []*analysis.Analyzer{vxcpurity.Analyzer, vxcnilness.Analyzer, vxcsa5012.Facts}
	irSkips    sync.Map
	pureStd    = map[string]bool{"errors": true, "fmt": true, "sort": true, "strings": true, "net/http": true, "time": true}
)

var hookIR = sync.OnceFunc(func() {
	skip := func(pkg *types.Package) func(*types.Func) bool {
		if f, ok := irSkips.Load(pkg); ok {
			return f.(func(*types.Func) bool)
		}
		return nil
	}
	vxcir.SkipBodies = skip
})

func (n *node) skipsIR() bool {
	hookIR()
	if pureStd[n.pkg.Path()] {
		return false
	}
	for _, a := range n.run {
		if n.reports[a] {
			return false
		}
		if a != vxcbuildir.Analyzer && buildsIR(a) && !slices.ContainsFunc(irFactOnly, func(f *analysis.Analyzer) bool { return f.Name == a.Name }) {
			return false
		}
	}
	return true
}

func buildsIR(a *analysis.Analyzer) bool {
	deps := closure(a.Requires)
	return slices.Contains(deps, vxcbuildir.Analyzer)
}

func factless(fn *types.Func) bool {
	sig := fn.Signature()
	if sig.TypeParams().Len() > 0 || sig.RecvTypeParams().Len() > 0 {
		return false
	}
	params, results := sig.Params(), sig.Results()
	for v := range results.Variables() {
		if b, ok := v.Type().Underlying().(*types.Basic); !ok || b.Kind() == types.UnsafePointer {
			return false
		}
	}
	basic := true
	for v := range params.Variables() {
		switch v.Type().Underlying().(type) {
		case *types.Slice, *types.TypeParam, *types.Interface:
			return false
		}
		basic = basic && plain(v.Type())
	}
	return results.Len() == 0 || !basic
}

func plain(t types.Type) bool {
	switch u := t.Underlying().(type) {
	case *types.Basic:
		return true
	case *types.Struct:
		for f := range u.Fields() {
			if !plain(f.Type()) {
				return false
			}
		}
		return true
	}
	return false
}

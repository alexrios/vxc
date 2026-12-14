package taint

import (
	"go/token"
	"testing"

	"golang.org/x/tools/go/analysis/passes/buildssa"
	"golang.org/x/tools/go/ssa"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/ssautil"
)

func TestGraphFallsBackWhenSharedGraphIsNil(t *testing.T) {
	prog := ssa.NewProgram(token.NewFileSet(), 0)
	funcs := []*ssa.Function{nil, {Prog: prog}}
	shared := ssautil.NewPackageAnalysisCache(&buildssa.SSA{SrcFuncs: funcs})
	a := New(&Config{})
	a.loadGraph = shared.CallGraph
	a.Analyze(prog, funcs[1:])
	if a.callGraph != nil || a.loadGraph == nil {
		t.Fatal("analysis loaded the graph before it was needed")
	}
	g := a.graph()
	if g == nil || a.graph() != g {
		t.Fatal("expected a cached fallback graph")
	}
}

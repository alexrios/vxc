// Package ssautil holds the SSA helpers of the gosec port.
package ssautil

import (
	"sync"

	"golang.org/x/tools/go/analysis/passes/buildssa"
	"golang.org/x/tools/go/callgraph"
	"golang.org/x/tools/go/callgraph/cha"
)

type packageAnalysisCache struct {
	ssa *buildssa.SSA

	callGraphOnce sync.Once
	callGraph     *callgraph.Graph
}

// NewPackageAnalysisCache returns the cache of what the SSA analyzers of one package share, the call graph built once.
func NewPackageAnalysisCache(ssaResult *buildssa.SSA) *packageAnalysisCache {
	return &packageAnalysisCache{ssa: ssaResult}
}

func (c *packageAnalysisCache) CallGraph() *callgraph.Graph {
	if c == nil {
		return nil
	}

	c.callGraphOnce.Do(func() {
		if c.ssa == nil || len(c.ssa.SrcFuncs) == 0 || c.ssa.SrcFuncs[0] == nil {
			return
		}
		c.callGraph = cha.CallGraph(c.ssa.SrcFuncs[0].Prog)
	})

	return c.callGraph
}

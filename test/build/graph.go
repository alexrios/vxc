package build

import (
	"context"
	"slices"
	"strings"
)

// Node is one package of a Graph as go list reports it, including the test variants that go list -test adds.
type Node struct {
	listed
	Name         string
	DepOnly      bool
	ForTest      string
	CXXFiles     []string
	HFiles       []string
	TestGoFiles  []string
	XTestGoFiles []string
	EmbedFiles   []string
}

// Graph is the package graph of a go list -deps -test run, with no build behind it.
type Graph struct {
	nodes map[string]*Node
	order []string
}

const graphFields = "ImportPath,Name,Dir,Standard,Goroot,DepOnly,ForTest,Deps,Imports,ImportMap,GoFiles,IgnoredGoFiles,IgnoredOtherFiles,CgoFiles,CFiles,CXXFiles,SFiles,HFiles,SysoFiles,TestGoFiles,XTestGoFiles,EmbedFiles,DefaultGODEBUG,Module,Error"

// LoadGraph runs go list -deps -test over patterns from dir and returns the graph without compiling anything.
func LoadGraph(ctx context.Context, dir string, env, flags, patterns []string) (*Graph, error) {
	all, err := listAs[Node](ctx, dir, env, graphFields, slices.Concat([]string{"-test", "-deps"}, flags, patterns))
	if err != nil {
		return nil, err
	}
	g := &Graph{nodes: make(map[string]*Node, len(all))}
	for i := range all {
		n := &all[i]
		if len(n.CompiledGoFiles) == 0 {
			n.CompiledGoFiles = n.GoFiles
		}
		if _, dup := g.nodes[n.ImportPath]; !dup {
			g.order = append(g.order, n.ImportPath)
		}
		g.nodes[n.ImportPath] = n
	}
	return g, nil
}

// Node returns the package with the given go list import path, variant suffix included.
func (g *Graph) Node(id string) (*Node, bool) {
	n, ok := g.nodes[id]
	return n, ok
}

// Order lists every package after all of its imports.
func (g *Graph) Order() []string { return slices.Clone(g.order) }

// Deps returns the sorted transitive imports of id, as go list reports them in its Deps field.
func (g *Graph) Deps(id string) []string {
	n, ok := g.nodes[id]
	if !ok {
		return nil
	}
	return slices.Sorted(slices.Values(n.Deps))
}

func (n *Node) goVersion() string {
	return moduleGoVersion(n.Module)
}

func isTestMain(id string) bool {
	return !strings.Contains(id, " [") && strings.HasSuffix(id, ".test")
}

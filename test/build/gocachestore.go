package build

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/vxc/test/gocache"
)

type gocacheStore struct {
	r   *gocache.Resolver
	mu  sync.Mutex
	ids map[string]string
}

func newGocacheStore(ctx context.Context, dir string, env []string, hashCache string, now func() time.Time) *gocacheStore {
	genv, cacheDir, err := gocache.LoadEnv(ctx, dir, env)
	if err != nil || cacheDir == "" || cacheDir == "off" {
		return nil
	}
	r := gocache.NewResolver(gocache.Cache{Dir: cacheDir, Now: now}, genv, now)
	r.HashCache = hashCache
	return &gocacheStore{r: r, ids: map[string]string{"unsafe": ""}}
}

func (g *gocacheStore) set(id, buildID string) {
	g.mu.Lock()
	g.ids[id] = buildID
	g.mu.Unlock()
}

func (g *gocacheStore) depIDs(imports []string) ([]string, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]string, 0, len(imports))
	for _, imp := range imports {
		id, ok := g.ids[imp]
		if !ok {
			return nil, false
		}
		out = append(out, id)
	}
	return out, true
}

func orderedImports(n *Node) []string {
	type pair struct{ raw, id string }
	byFinal := map[string]string{}
	for raw, final := range n.ImportMap {
		byFinal[final] = raw
	}
	var ps []pair
	for _, imp := range n.Imports {
		if imp == "C" {
			continue
		}
		raw := imp
		if r, ok := byFinal[imp]; ok {
			raw = r
		}
		ps = append(ps, pair{raw, imp})
	}
	slices.SortFunc(ps, func(a, b pair) int { return strings.Compare(a.raw, b.raw) })
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.id
	}
	return out
}

func gocachePackage(n *Node) *gocache.Package {
	var mod struct{ Path, Version, GoVersion string }
	var m *gocache.Module
	if len(n.Module) > 0 && string(n.Module) != "null" && json.Unmarshal(n.Module, &mod) == nil {
		m = &gocache.Module{Path: mod.Path, Version: mod.Version, GoVersion: mod.GoVersion}
	}
	return &gocache.Package{
		ID: n.ImportPath, ImportPath: plain(n.ImportPath), Dir: n.Dir, Goroot: n.Goroot, Standard: n.Standard, Module: m,
		GoFiles: n.GoFiles, HFiles: headers(n.Dir), SFiles: n.SFiles, SysoFiles: n.SysoFiles, Imports: orderedImports(n),
		ForceLibrary: n.ForTest != "" && !strings.HasSuffix(plain(n.ImportPath), "_test"),
	}
}

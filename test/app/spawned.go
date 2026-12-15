package app

import (
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/test/resultcache"
	"github.com/versatile-sh/vxc/test/spawntrace"
)

type tracing struct {
	keys  map[string]cache.Key
	tree  map[string]bool
	roots []string
}

func traceRoots(root string) []string {
	roots := []string{root}
	if r := resolveLinks(root); r != root {
		roots = append(roots, r)
	}
	return roots
}

func tracedInputs(store resultcache.Results, ins []resultcache.Input, t spawntrace.Trace, roots, environ []string) (all []resultcache.Input, wrote []string) {
	out := slices.Clone(ins)
	for _, r := range t.Reads {
		name := r.Path
		for _, root := range roots {
			if name == root || strings.HasPrefix(name, root+"/") {
				name = store.Root + name[len(root):]
				break
			}
		}
		switch rel, ok := store.Relative(name); {
		case !ok:
		case r.Op == spawntrace.OpWrite:
			wrote = append(wrote, rel)
		default:
			out = append(out, resultcache.Input{Op: resultcache.DescendantOp(r.Op, rel), Name: rel})
		}
	}
	for _, kv := range environ {
		if name, _, ok := strings.Cut(kv, "="); ok && toolEnv(name) && !slices.Contains(store.Ignore, name) {
			out = append(out, resultcache.Input{Op: "getenv", Name: name})
		}
	}
	return resultcache.Normalize(out), wrote
}

func toolEnv(name string) bool {
	switch name {
	case "CC", "CXX", "CI", "TZ", "LANG":
		return true
	}
	return strings.HasPrefix(name, "GO") || strings.HasPrefix(name, "CGO_") || strings.HasPrefix(name, "LC_")
}

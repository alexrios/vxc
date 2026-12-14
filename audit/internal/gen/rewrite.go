package gen

import (
	"fmt"
	"go/ast"
	"sort"

	"github.com/versatile-sh/vxc/audit/internal/engine"
)

// Target is one mutant to build into a schemata binary: ID is the engine.MutantEnv value that selects it.
type Target struct {
	ID       int
	Function string
	File     string
	Line     int
	Operator string
	Original string
}

func rewriteFile(typed *engine.Typed, name string, src []byte, targets []Target) ([]byte, error) {
	file := typed.Files[name]
	if file == nil {
		return nil, fmt.Errorf("file %s is not in the package", name)
	}
	var edits []engine.Edit
	for _, group := range byFunction(targets) {
		fn := engine.FindFunc(typed.Fset, file, group[0].Function)
		if fn == nil {
			return nil, fmt.Errorf("function %s not found in %s", group[0].Function, name)
		}
		fnEdits, err := functionEdits(typed, name, src, fn, group)
		if err != nil {
			return nil, err
		}
		edits = append(edits, fnEdits...)
	}
	return engine.ApplyEdits(src, edits), nil
}

func byFunction(targets []Target) [][]Target {
	index := map[string]int{}
	var groups [][]Target
	for _, t := range targets {
		i, ok := index[t.Function]
		if !ok {
			i = len(groups)
			index[t.Function] = i
			groups = append(groups, nil)
		}
		groups[i] = append(groups[i], t)
	}
	return groups
}

func allOperators() engine.OpSet {
	return engine.Everything()
}

func functionEdits(typed *engine.Typed, name string, src []byte, fn *ast.FuncDecl, targets []Target) ([]engine.Edit, error) {
	sites, _ := engine.Collect(typed.Fset, src, fn.Body, engine.Config{Ops: allOperators(), Typed: typed, File: name, Signature: fn.Type})
	sort.SliceStable(targets, func(i, j int) bool { return targets[i].ID < targets[j].ID })
	used := map[int]bool{}
	var edits []engine.Edit
	for _, t := range targets {
		if t.Operator == engine.Extreme {
			edit, ok := engine.ExtremeEdit(typed.Fset, fn, t.ID)
			if !ok {
				return nil, fmt.Errorf("mutant %d: %s has no zero return", t.ID, t.Function)
			}
			edits = append(edits, edit)
			continue
		}
		i := matchSite(sites, used, t)
		if i < 0 {
			return nil, fmt.Errorf("mutant %d: no %s site %q at line %d of %s", t.ID, t.Operator, t.Original, t.Line, t.Function)
		}
		used[i] = true
		for _, pc := range sites[i].Placements() {
			edits = append(edits, engine.Edit{Start: pc.Start, End: pc.End, Rank: engine.Rank(t.Operator), ID: t.ID, Wrap: pc.Wrap})
		}
	}
	return edits, nil
}

func matchSite(sites []engine.Site, used map[int]bool, t Target) int {
	for i, s := range sites {
		if !used[i] && s.Operator == t.Operator && s.Line == t.Line && s.Original == t.Original {
			return i
		}
	}
	return -1
}

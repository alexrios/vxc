package replay

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/selecttest"
	"github.com/versatile-sh/vxc/audit/report"
)

func checkPrune(bug *Bug, witnesses []key, prune *report.Prune) {
	if !prune.Proven {
		bug.PruneUnproven = true
		bug.UnprovenReason = unprovenReason(prune)
		bug.Notes = append(bug.Notes, "prune_unproven: the reduced suite is not proven, so prune is not scored")
		return
	}
	removed := removedSet(prune)
	notePinned(bug, witnesses, prune)
	safe := false
	var kept, caught []string
	for _, w := range witnesses {
		if removed[w] {
			caught = append(caught, w.String())
			continue
		}
		safe = true
		kept = append(kept, w.String())
	}
	bug.PruneSafe = &safe
	bug.KeptFailing = kept
	bug.RemovedFailing = caught
}

func notePinned(bug *Bug, witnesses []key, prune *report.Prune) {
	for _, p := range prune.Pinned {
		k := key{p.Package, p.Name}
		if !slices.Contains(witnesses, k) {
			continue
		}
		by := "concurrency"
		if p.Commit != "" {
			by = p.Commit[:min(len(p.Commit), 12)]
		}
		bug.PinnedBy = append(bug.PinnedBy, fmt.Sprintf("%s: %s %s", k, by, p.Subject))
	}
}

func checkUnpinned(bug *Bug, witnesses []key, pinned, unpinned *report.Prune) {
	if !pinned.Proven {
		return
	}
	if !unpinned.Proven {
		bug.Notes = append(bug.Notes, "prune_unpinned_unproven: the suite without pinning is not proven, so its check is not scored: "+unprovenReason(unpinned))
		return
	}
	removedPinned := removedSet(pinned)
	removed := removedSet(unpinned)
	safe := false
	for _, w := range witnesses {
		if !removed[w] {
			safe = true
		}
		if removed[w] && !removedPinned[w] {
			bug.PinnedWitness = true
		}
	}
	bug.PruneSafeUnpinned = &safe
}

func noteRemovedWitnesses(bug *Bug, witnesses []key, unpinned *report.Mutation) {
	if unpinned.Prune == nil || !unpinned.Prune.Proven {
		return
	}
	removed := removedSet(unpinned.Prune)
	for _, t := range unpinned.Tests {
		k := key{t.Package, t.Name}
		if removed[k] && slices.Contains(witnesses, k) {
			bug.Notes = append(bug.Notes, fmt.Sprintf("removed witness %s: covers %d mutant sites, kills %d mutants (%d only it kills)", k, t.Covers, t.Kills, t.UniqueKills))
		}
	}
}

func unprovenReason(prune *report.Prune) string {
	if len(prune.UnprovenReasons) == 0 {
		return "no reason recorded"
	}
	return strings.Join(prune.UnprovenReasons, "; ")
}

func removedSet(prune *report.Prune) map[key]bool {
	removed := map[key]bool{}
	for _, r := range prune.Removed {
		removed[key{r.Package, r.Name}] = true
	}
	return removed
}

func checkSelect(bug *Bug, witnesses []key, sel selecttest.Result, err error) {
	if err != nil {
		bug.Notes = append(bug.Notes, "select: "+firstLine(err.Error()))
		return
	}
	got := map[key]bool{}
	var reasons []string
	for _, c := range sel.Tests {
		got[key{c.Package, c.Name}] = true
		reasons = append(reasons, c.Reasons...)
	}
	var missed []string
	for _, w := range witnesses {
		if !got[w] {
			missed = append(missed, w.String())
		}
	}
	safe := len(missed) == 0
	bug.SelectSafe = &safe
	bug.SelectMissed = missed
	if !safe {
		slices.Sort(reasons)
		bug.SelectReasons = slices.Compact(reasons)
	}
}

func testDecls(name string, src []byte) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", name, err)
	}
	var names []string
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Test") {
			names = append(names, fn.Name.Name)
		}
	}
	return names, nil
}

package mutate

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/history"
	"github.com/versatile-sh/vxc/audit/internal/mutate/prune"
	"github.com/versatile-sh/vxc/audit/report"
)

const (
	maxPruneRounds      = 3
	maxConcurrencyPinMS = 500
)

type pruneOutcome struct {
	kept       []testID
	still      int
	proven     bool
	checked    int
	timeout    int
	reduced    bool
	restored   []report.Restored
	dependents []report.OrderDependent
	reasons    []string
}

const removedReason = "redundant: every block it covers and every mutant it kills is covered and killed by kept tests"

func (m *modRun) procWalls() map[string]int64 {
	wall := map[string]int64{}
	for _, p := range m.pkgs {
		for _, in := range p.infos {
			wall[testID{Pkg: p.pkg.ImportPath, Name: in.Name}.String()] = ms(in.Proc)
		}
	}
	return wall
}

func (m *modRun) removable(p *pkgRun, t report.TestResult) bool {
	return t.Covers > 0 && !p.failed(t.Name)
}

func (m *modRun) blockItems(items map[string][]string) {
	for _, p := range m.pkgs {
		for _, t := range p.tests {
			if !m.removable(p, t) {
				continue
			}
			name := testID{Pkg: t.Package, Name: t.Name}.String()
			for _, b := range p.blocks[t.Name] {
				key := "b" + strconv.Itoa(b)
				items[key] = append(items[key], name)
			}
		}
	}
}

func (m *modRun) pruneSuite(ctx context.Context) error {
	pinned, seed, err := m.pinnedTests(ctx)
	if err != nil {
		return err
	}
	m.pinned = pinned
	wall := m.procWalls()
	killed := map[string][]string{}
	var universe []siteRef
	for _, p := range m.pkgs {
		for i, mu := range p.mutants {
			if (mu.Status != report.Killed && mu.Status != report.TimedOut) || len(mu.KilledBy) == 0 {
				continue
			}
			ids := parseTests(p.pkg.ImportPath, mu.KilledBy)
			names := make([]string, len(ids))
			for k, id := range ids {
				names[k] = id.String()
			}
			killed["m"+strconv.Itoa(mu.ID)] = names
			universe = append(universe, siteRef{p: p, i: i})
		}
	}
	m.blockItems(killed)
	out, err := m.verifyPrune(ctx, coverSetIDs(killed, wall, seed), universe)
	if err != nil {
		return err
	}
	m.prune = m.pruneReport(out)
	if out.proven {
		m.candidates = m.pruneCandidates(m.prune.Removed, universe)
	}
	return nil
}

func (m *modRun) pinnedTests(ctx context.Context) ([]report.PinnedTest, []string, error) {
	if m.opts.PinHistory == 0 {
		return nil, nil, nil
	}
	pins, top, err := m.historyPins(ctx)
	if err != nil {
		return nil, nil, err
	}
	var refs []report.PinnedTest
	var names []string
	for _, p := range m.pkgs {
		dir, err := pinDir(top, p)
		if err != nil {
			return nil, nil, err
		}
		conc := p.concurrentTests()
		for _, t := range p.tests {
			ref := report.PinnedTest{Package: t.Package, Name: t.Name}
			if pin, ok := pins[history.Key(dir, t.Name)]; ok {
				ref.Commit, ref.Subject = pin.Commit, pin.Subject
			} else if why, ok := concurrencyPin(conc, t); ok {
				ref.Subject = concurrencyPinReason + why
			} else {
				continue
			}
			refs = append(refs, ref)
			names = append(names, testID{Pkg: t.Package, Name: t.Name}.String())
		}
	}
	sortPinned(refs)
	return refs, names, nil
}

func (m *modRun) historyPins(ctx context.Context) (map[string]history.Pin, string, error) {
	pins, err := history.Pinned(ctx, m.opts.Root, m.opts.PinHistory)
	if err != nil || len(pins) == 0 {
		return nil, "", err
	}
	top, err := history.Top(ctx, m.opts.Root)
	if err != nil {
		return nil, "", fmt.Errorf("pinned tests: %w", err)
	}
	return pins, top, nil
}

func pinDir(top string, p *pkgRun) (string, error) {
	if top == "" {
		return "", nil
	}
	rel, err := filepath.Rel(top, p.pkg.Dir)
	if err != nil {
		return "", fmt.Errorf("pinned tests of %s: %w", p.pkg.ImportPath, err)
	}
	return filepath.ToSlash(rel), nil
}

func sortPinned(refs []report.PinnedTest) {
	sort.Slice(refs, func(i, j int) bool {
		if refs[i].Package != refs[j].Package {
			return refs[i].Package < refs[j].Package
		}
		return refs[i].Name < refs[j].Name
	})
}

func coverSetIDs(items map[string][]string, wall map[string]int64, seed []string) []testID {
	names := prune.SeededCover(items, wall, seed)
	ids := make([]testID, len(names))
	for i, n := range names {
		ids[i] = parseID(n)
	}
	return ids
}

func (m *modRun) verifyPrune(ctx context.Context, kept []testID, universe []siteRef) (pruneOutcome, error) {
	var restored []report.Restored
	var dependents []report.OrderDependent
	for round := 1; ; round++ {
		red, err := m.reduce(ctx, kept)
		if err != nil {
			return pruneOutcome{}, err
		}
		kept = red.kept
		restored = append(restored, red.restored...)
		dependents = append(dependents, red.dependents...)
		still, timeouts, missing, err := m.verifyKept(ctx, kept, universe)
		if err != nil {
			return pruneOutcome{}, err
		}
		out := pruneOutcome{kept: kept, still: still, checked: len(universe), timeout: timeouts, reduced: red.verified,
			proven: red.verified && len(missing) == 0, restored: restored, dependents: dependents, reasons: red.reasons}
		if red.verified && len(missing) > 0 {
			out.reasons = []string{survivorReason(missing, len(universe), round)}
		}
		if out.proven || !red.verified || round == maxPruneRounds {
			return out, nil
		}
		kept = m.addKillers(kept, missing)
	}
}

func survivorReason(missing []siteRef, universe, rounds int) string {
	const shown = 3
	var sites []string
	for _, ref := range missing[:min(len(missing), shown)] {
		mu := ref.p.mutants[ref.i]
		sites = append(sites, fmt.Sprintf("%s:%d %s killed alone by %s", mu.File, mu.Line, mu.Operator, strings.Join(mu.KilledBy, "+")))
	}
	return fmt.Sprintf("%d of %d mutants survive the kept tests after %d rounds (%s)", len(missing), universe, rounds, strings.Join(sites, "; "))
}

func (m *modRun) verifyKept(ctx context.Context, kept []testID, universe []siteRef) (int, int, []siteRef, error) {
	if len(universe) == 0 {
		return 0, 0, nil, nil
	}
	stages := m.byPackage(kept)
	killed := make([]bool, len(universe))
	timedOut := make([]bool, len(universe))
	runs := make([]int, len(universe))
	errs := make([]error, len(universe))
	parallel(1, len(universe), func(k int) {
		id := strconv.Itoa(universe[k].p.sites[universe[k].i].ID)
		for _, st := range stages {
			res := runBinaryLimited(ctx, st.pkg.pkg.Dir, childEnv(m.opts.Env, engine.MutantEnv+"="+id), m.timeout(st), st.pkg.residentLimit(), st.pkg.mutBinary,
				"-test.count=1", "-test.run", quoteNames(st.names))
			runs[k]++
			if errs[k] = res.Err; errs[k] != nil {
				return
			}
			timedOut[k] = res.TimedOut
			if killed[k] = res.Failed || res.TimedOut; killed[k] {
				return
			}
		}
	})
	still, timeouts := 0, 0
	var missing []siteRef
	for k, ref := range universe {
		ref.p.result.Executions += runs[k]
		if errs[k] != nil {
			return 0, 0, nil, errs[k]
		}
		if killed[k] {
			still++
			if timedOut[k] {
				timeouts++
			}
			continue
		}
		missing = append(missing, ref)
	}
	return still, timeouts, missing, nil
}

func (m *modRun) addKillers(kept []testID, missing []siteRef) []testID {
	set := toIDSet(kept)
	for _, ref := range missing {
		for _, id := range parseTests(ref.p.pkg.ImportPath, ref.p.mutants[ref.i].KilledBy) {
			set[id] = true
		}
	}
	return sortedIDs(set)
}

func (m *modRun) pruneReport(out pruneOutcome) *report.Prune {
	keep := toIDSet(out.kept)
	pr := &report.Prune{
		Kept:            []report.TestRef{},
		Removed:         []report.TestRef{},
		VerifiedMutants: out.checked,
		StillKilled:     out.still,
		TimeoutVerified: out.timeout,
		Proven:          out.proven,
		ReducedVerified: out.reduced,
		Restored:        out.restored,
		OrderDependent:  out.dependents,
		Operator:        m.operator,
		Pinned:          m.pinned,
	}
	if !out.proven {
		pr.UnprovenReasons = out.reasons
	}
	for _, p := range m.pkgs {
		pr.PackageOverheadMS += ms(p.overhead)
		for _, in := range p.infos {
			pr.WallBeforeMS += ms(in.Proc)
		}
		for _, t := range p.tests {
			ref := report.TestRef{Package: t.Package, Name: t.Name, WallMS: t.WallMS}
			switch {
			case keep[testID{Pkg: t.Package, Name: t.Name}]:
				pr.Kept = append(pr.Kept, ref)
			case m.removable(p, t):
				pr.Removed = append(pr.Removed, ref)
			}
		}
	}
	pr.WallAfterMS = pr.WallBeforeMS
	for _, ref := range pr.Removed {
		pr.WallAfterMS -= ref.WallMS
	}
	if !pr.Proven {
		pr.Unproven, pr.Removed, pr.WallAfterMS = pr.Removed, []report.TestRef{}, pr.WallBeforeMS
	}
	sortRefs(pr.Kept)
	sortRefs(pr.Removed)
	return pr
}

func (p *pkgRun) failed(name string) bool {
	for _, in := range p.infos {
		if in.Name == name {
			return in.Failed
		}
	}
	return false
}

func sortRefs(refs []report.TestRef) {
	sort.Slice(refs, func(i, j int) bool {
		if refs[i].Package != refs[j].Package {
			return refs[i].Package < refs[j].Package
		}
		return refs[i].Name < refs[j].Name
	})
}

func (m *modRun) pruneCandidates(removed []report.TestRef, universe []siteRef) []report.DeletionCandidate {
	kept := map[testID]bool{}
	for _, r := range m.prune.Kept {
		kept[testID{Pkg: r.Package, Name: r.Name}] = true
	}
	kills := map[testID]int{}
	for _, p := range m.pkgs {
		for _, t := range p.tests {
			kills[testID{Pkg: t.Package, Name: t.Name}] = t.Kills
		}
	}
	var out []report.DeletionCandidate
	for _, r := range removed {
		id := testID{Pkg: r.Package, Name: r.Name}
		shared := map[testID]bool{}
		for _, ref := range universe {
			killers := parseTests(ref.p.pkg.ImportPath, ref.p.mutants[ref.i].KilledBy)
			if !slices.Contains(killers, id) {
				continue
			}
			for _, k := range killers {
				if kept[k] {
					shared[k] = true
				}
			}
		}
		out = append(out, report.DeletionCandidate{
			Package:  r.Package,
			Test:     r.Name,
			WallMS:   r.WallMS,
			Kills:    kills[id],
			Subsumed: displayTests(r.Package, sortedIDs(shared)),
			Reason:   removedReason,
		})
	}
	return out
}

func mergePrune(out *report.Mutation, pr *report.Prune) {
	if out.Prune == nil || pr == nil {
		return
	}
	out.Prune.Kept = append(out.Prune.Kept, pr.Kept...)
	out.Prune.Removed = append(out.Prune.Removed, pr.Removed...)
	out.Prune.Unproven = append(out.Prune.Unproven, pr.Unproven...)
	out.Prune.Pinned = append(out.Prune.Pinned, pr.Pinned...)
	out.Prune.TimeoutVerified += pr.TimeoutVerified
	out.Prune.VerifiedMutants += pr.VerifiedMutants
	out.Prune.StillKilled += pr.StillKilled
	out.Prune.WallBeforeMS += pr.WallBeforeMS
	out.Prune.WallAfterMS += pr.WallAfterMS
	out.Prune.PackageOverheadMS += pr.PackageOverheadMS
	out.Prune.Proven = out.Prune.Proven && pr.Proven
	out.Prune.ReducedVerified = out.Prune.ReducedVerified && pr.ReducedVerified
	out.Prune.Restored = append(out.Prune.Restored, pr.Restored...)
	out.Prune.OrderDependent = append(out.Prune.OrderDependent, pr.OrderDependent...)
	out.Prune.UnprovenReasons = append(out.Prune.UnprovenReasons, pr.UnprovenReasons...)
	if !out.Prune.Proven {
		out.Prune.Unproven = append(out.Prune.Unproven, out.Prune.Removed...)
		out.Prune.Removed = []report.TestRef{}
	}
}

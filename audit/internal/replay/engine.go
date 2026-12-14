package replay

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/internal/mutate"
	"github.com/versatile-sh/vxc/audit/internal/selecttest"
	"github.com/versatile-sh/vxc/audit/report"
)

type session struct {
	opts Options
	tmp  string
}

func checkBug(ctx context.Context, w work, s session, bug *Bug, witnesses []key) error {
	loaded, err := loadPackages(ctx, w.goDir, existingPatterns(w.goDir, w.pkgs))
	if err != nil {
		return err
	}
	pkgs := selectMutationPackages(w.goDir, loaded, w.codeDirs, witnesses)
	paths := importPaths(pkgs)
	prune, err := s.runMutation(ctx, w.goDir, pkgs, true, s.opts.PinHistory)
	if err != nil {
		return fmt.Errorf("prune pass: %w", err)
	}
	unpinned := prune
	if prune.Prune.Proven && len(prune.Prune.Pinned) > 0 {
		if unpinned, err = s.runMutation(ctx, w.goDir, pkgs, true, 0); err != nil {
			return fmt.Errorf("unpinned prune pass: %w", err)
		}
	}
	m, err := selecttest.Record(ctx, w.goDir, paths)
	if err != nil {
		return fmt.Errorf("record selection: %w", err)
	}
	changed, err := changedFunctions(ctx, w)
	if err != nil {
		return err
	}
	checkPrune(bug, witnesses, prune.Prune)
	checkUnpinned(bug, witnesses, prune.Prune, unpinned.Prune)
	noteRemovedWitnesses(bug, witnesses, unpinned)
	if err := setState(ctx, w.wt, w.parent, w.code); err != nil {
		return err
	}
	sel, selErr := selecttest.Select(ctx, w.goDir, m, w.c.SHA, paths)
	checkSelect(bug, witnesses, sel, selErr)
	return s.checkFlagged(ctx, w, bug, paths, changed)
}

func (s session) checkFlagged(ctx context.Context, w work, bug *Bug, paths []string, changed map[fnRef]string) error {
	if err := setState(ctx, w.wt, w.parent, w.all); err != nil {
		return err
	}
	parent, err := loadPackages(ctx, w.goDir, paths)
	if err != nil {
		return err
	}
	if missing := missingPaths(paths, parent); len(missing) > 0 {
		bug.Notes = append(bug.Notes, "flagged: packages missing at the parent: "+strings.Join(missing, ", "))
		return nil
	}
	mut, err := s.runMutation(ctx, w.goDir, parent, false, 0)
	if err != nil {
		return fmt.Errorf("flagged pass: %w", err)
	}
	funcs := flaggedFunctions(mut.Mutants, changed)
	flagged := len(funcs) > 0
	bug.Flagged = &flagged
	bug.FlaggedFunctions = funcs
	return nil
}

func (s session) runMutation(ctx context.Context, goDir string, pkgs []golist.Package, prune bool, pinHistory int) (*report.Mutation, error) {
	return mutate.Run(ctx, mutate.Options{
		Root:       goDir,
		Jobs:       s.opts.Jobs,
		Operators:  s.opts.Operators,
		Prune:      prune,
		PinHistory: max(pinHistory, 0),
		Log:        io.Discard,
	}, pkgs)
}

func loadPackages(ctx context.Context, dir string, patterns []string) ([]golist.Package, error) {
	if len(patterns) == 0 {
		return nil, nil
	}
	pkgs, err := golist.Load(ctx, dir, patterns)
	if err != nil {
		return nil, fmt.Errorf("list packages: %w", err)
	}
	var out []golist.Package
	for _, p := range pkgs {
		if p.Error == nil {
			out = append(out, p)
		}
	}
	return out, nil
}

func selectMutationPackages(goDir string, pkgs []golist.Package, codeDirs map[string]bool, witnesses []key) []golist.Package {
	witnessPkgs := map[string]bool{}
	for _, k := range witnesses {
		witnessPkgs[k.Package] = true
	}
	var out []golist.Package
	for _, p := range pkgs {
		rel, err := filepath.Rel(goDir, p.Dir)
		if err != nil {
			continue
		}
		if codeDirs[filepath.ToSlash(rel)] || witnessPkgs[p.ImportPath] {
			out = append(out, p)
		}
	}
	return out
}

func importPaths(pkgs []golist.Package) []string {
	out := make([]string, 0, len(pkgs))
	for _, p := range pkgs {
		out = append(out, p.ImportPath)
	}
	slices.Sort(out)
	return out
}

func missingPaths(paths []string, pkgs []golist.Package) []string {
	have := map[string]bool{}
	for _, p := range pkgs {
		have[p.ImportPath] = true
	}
	var out []string
	for _, p := range paths {
		if !have[p] {
			out = append(out, p)
		}
	}
	return out
}

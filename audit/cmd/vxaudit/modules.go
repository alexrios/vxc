package main

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/merge"
	"github.com/versatile-sh/vxc/audit/report"
)

const (
	modulesAll  = "all"
	modulesRoot = "root"
)

const staticGrace = 30 * time.Second

var skippedModuleDirs = []string{".git", "vendor", "testdata", "node_modules"}

func analyzeModules(ctx context.Context, root string, opts options) (*report.Report, error) {
	rep, err := analyzeModule(ctx, root, opts)
	if err != nil || opts.modules == modulesRoot || !slices.Equal(opts.patterns, []string{"./..."}) {
		return rep, err
	}
	reports := []*report.Report{rep}
	partial := false
	var staticOnly []string
	for _, dir := range nestedModules(root) {
		subCtx, subOpts := ctx, opts
		if ctx.Err() != nil || (opts.budget > 0 && !time.Now().Before(opts.deadline)) {
			partial = true
			var cancel context.CancelFunc
			subCtx, cancel = context.WithTimeout(context.WithoutCancel(ctx), staticGrace)
			defer cancel()
			subOpts = withoutDynamicPasses(opts)
			staticOnly = append(staticOnly, mustRel(root, dir))
		}
		sub, err := analyzeModule(subCtx, dir, subOpts)
		if err != nil {
			return nil, err
		}
		prefixPaths(sub, mustRel(root, dir))
		reports = append(reports, sub)
	}
	if len(staticOnly) > 0 {
		fmt.Fprintf(os.Stderr, "vxaudit: budget or interruption before %s: their static findings are complete (the count matches a run without -mutate) but nothing there was mutated\n", strings.Join(staticOnly, ", "))
	}
	if len(reports) == 1 {
		rep.Partial = rep.Partial || partial
		return rep, nil
	}
	merged, err := merge.Merge(reports...)
	if err == nil && partial {
		merged.Partial = true
	}
	return merged, err
}

func withoutDynamicPasses(opts options) options {
	opts.mutate, opts.scale, opts.perfProve = false, false, false
	return opts
}

func mustRel(root, dir string) string {
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return dir
	}
	return filepath.ToSlash(rel)
}

func nestedModules(root string) []string {
	var dirs []string
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		if path != root && (slices.Contains(skippedModuleDirs, d.Name()) || strings.HasPrefix(d.Name(), ".") || strings.HasPrefix(d.Name(), "_")) {
			return filepath.SkipDir
		}
		if path == root {
			return nil
		}
		if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil && hasTests(path) {
			dirs = append(dirs, path)
		}
		return nil
	})
	slices.Sort(dirs)
	return dirs
}

func hasTests(dir string) bool {
	found := false
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || found {
			return filepath.SkipAll
		}
		if d.IsDir() && path != dir && slices.Contains(skippedModuleDirs, d.Name()) {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), "_test.go") {
			found = true
		}
		return nil
	})
	return found
}

func prefixPaths(r *report.Report, rel string) {
	join := func(file string) string {
		if file == "" || filepath.IsAbs(file) {
			return file
		}
		return rel + "/" + file
	}
	for i := range r.Findings {
		r.Findings[i].File = join(r.Findings[i].File)
	}
	for i := range r.Perf {
		r.Perf[i].File = join(r.Perf[i].File)
	}
	if r.Mutation == nil {
		return
	}
	for i := range r.Mutation.Mutants {
		m := &r.Mutation.Mutants[i]
		if m.File != "" && strings.HasPrefix(m.Key, m.File) {
			m.Key = join(m.Key)
		}
		m.File = join(m.File)
	}
}

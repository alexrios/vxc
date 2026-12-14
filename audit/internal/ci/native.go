package ci

import (
	"context"
	"fmt"

	"github.com/versatile-sh/vxc/audit/internal/golist"
)

// Native plans from the impact map or the import graph and runs content-addressed test binaries of its own.
type Native struct {
	lst  *listing
	fast bool
}

// Plan lists the module once and plans from the impact map in the cache, or from the import graph without one.
func (n *Native) Plan(ctx context.Context, opts Options) (Plan, []golist.Package, error) {
	if reason, fast, byHistory := fastDecision(opts); fast {
		fp := fastPlan(ctx, opts, reason)
		engage := ""
		if byHistory {
			engage, byHistory = engageByDiff(opts, fp.Files)
		}
		if !byHistory {
			n.fast = true
			return fp, nil, nil
		}
		opts.Force = true
		opts.logf("selecting tests: %s", engage)
	}
	lst, err := load(ctx, opts)
	if err != nil {
		return Plan{}, nil, fmt.Errorf("list: %w", err)
	}
	n.lst = lst
	plan, err := MakePlan(ctx, opts, lst)
	return plan, lst.tested, err
}

// Run builds the planned binaries in one batch, vets the packages concurrently and runs the tests.
func (n *Native) Run(ctx context.Context, opts Options, plan Plan) (BuildStats, RunStats, error) {
	if n.fast {
		run := runWithGoTest(ctx, opts, patternPlan(opts))
		if run.Pass {
			saveFull(opts.CacheDir, run.WallMS)
		}
		return BuildStats{}, run, nil
	}
	if opts.GoTest {
		return BuildStats{Packages: len(plan.Targets)}, runWithGoTest(ctx, opts, plan), nil
	}
	vetted := make(chan map[string]string, 1)
	var vetMS int64
	go func() {
		if opts.NoVet {
			vetted <- map[string]string{}
			return
		}
		began := opts.Now()
		defer func() { vetMS = opts.Now().Sub(began).Milliseconds() }()
		vetted <- Vet(ctx, opts, targetPaths(plan.Targets), n.dirs())
	}()
	prep := newPrepared(opts, plan.Targets)
	if err := prep.fill(ctx, opts, plan.Targets, n.lst); err != nil {
		<-vetted
		return prep.stats, RunStats{}, fmt.Errorf("build: %w", err)
	}
	built := make(chan struct{})
	go func() {
		defer close(built)
		if len(prep.missing) > 0 {
			buildMissing(ctx, opts, prep.bins, prep.missing)
		}
	}()
	known := loadWalls(opts.CacheDir)
	var cached, late []Binary
	for _, b := range prep.bins {
		if b.Cached {
			cached = append(cached, b)
		}
	}
	early := RunTests(ctx, opts, plan, cached, known)
	<-built
	for _, b := range prep.bins {
		if !b.Cached {
			late = append(late, b)
		}
	}
	run := mergeRuns(early, RunTests(ctx, opts, plan, late, known))
	stats := prep.finish(opts)
	saveWalls(opts.CacheDir, known, run)
	run.applyVet(<-vetted)
	run.VetMS = vetMS
	if run.Pass {
		savePipeline(opts.CacheDir, plan, run, stats)
	}
	return stats, run, nil
}

func (n *Native) dirs() map[string]string {
	out := map[string]string{}
	for _, p := range n.lst.tested {
		out[p.ImportPath] = p.Dir
	}
	return out
}

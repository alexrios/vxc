package ci

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

// Result is one CI pass: the plan, the build, the run and the wall of each stage.
type Result struct {
	Plan  Plan          `json:"plan"`
	Build BuildStats    `json:"build"`
	Run   RunStats      `json:"run"`
	Pass  bool          `json:"pass"`
	Shard *report.Shard `json:"shard,omitempty"`
	Wall  int64         `json:"wall_ms"`

	Packages []golist.Package `json:"-"`
}

// GoChanged reports whether the diff touches any Go source.
func (r *Result) GoChanged() bool {
	for _, f := range r.Plan.Files {
		if strings.HasSuffix(f, ".go") {
			return true
		}
	}
	return false
}

// Backend plans the tests a diff can affect and runs them; Native is the built-in one, and another test runner can replace it.
type Backend interface {
	Plan(ctx context.Context, opts Options) (Plan, []golist.Package, error)
	Run(ctx context.Context, opts Options, plan Plan) (BuildStats, RunStats, error)
}

// Execute plans, builds and runs the tests the changes since opts.Base can affect with opts.Backend, Native when unset.
func Execute(ctx context.Context, opts Options) (*Result, error) {
	start := opts.Now()
	backend := opts.Backend
	if backend == nil {
		backend = &Native{}
	}
	if opts.Shard.On() || opts.Force {
		opts.NoFast = true
	}
	plan, pkgs, err := backend.Plan(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("plan: %w", err)
	}
	opts.logf("plan: %s, %d packages: %s", plan.Mode, len(plan.Targets), plan.Reason)
	runPlan := plan
	var info *report.Shard
	if opts.Shard.On() {
		var digest string
		runPlan, digest = ShardPlan(plan, opts.Shard)
		info = ShardInfo(opts.Shard, digest, "")
		opts.logf("shard %d/%d: %d of %d targets", opts.Shard.Index, opts.Shard.Count, len(runPlan.Targets), len(plan.Targets))
	}
	built, run, err := backend.Run(ctx, opts, runPlan)
	if err != nil {
		return nil, err
	}
	opts.logf("build: %d reused, %d built, %d failed in %dms", built.Reused, built.Built, built.Failed, built.WallMS)
	return &Result{Plan: plan, Build: built, Run: run, Pass: run.Pass, Packages: pkgs, Shard: info, Wall: opts.Now().Sub(start).Milliseconds()}, nil
}

// Summary writes a short human report of r.
func (r *Result) Summary(w io.Writer) {
	fmt.Fprintf(w, "vxaudit ci: %s (%s)\n", verdict(r.Pass), r.Plan.Reason)
	fmt.Fprintf(w, "  plan %dms, build %dms (%d reused, %d built), run %dms, total %dms\n", r.Plan.PlanMS, r.Build.WallMS, r.Build.Reused, r.Build.Built, r.Run.WallMS, r.Wall)
	if r.Run.Runner != "" {
		fmt.Fprintf(w, "  runner %s: %s\n", r.Run.Runner, r.Run.RunnerReason)
	}
	fmt.Fprintf(w, "  %d tests in %d packages, %d failed, %d flaky\n", r.Run.Tests, len(r.Run.Packages), r.Run.Failed, r.Run.Flaky)
	for _, p := range r.Run.Packages {
		for _, t := range p.Tests {
			if t.Status == StatusFlaky {
				fmt.Fprintf(w, "  FLAKY %s %s (%d attempts)\n", p.Package, t.Name, t.Attempts)
			}
		}
		if p.Failed {
			fmt.Fprintf(w, "  FAIL %s\n%s\n", p.Package, indent(firstNonEmpty(firstNonEmpty(p.BuildErr, p.VetErr), p.Output)))
		}
	}
}

func verdict(pass bool) string {
	if pass {
		return "pass"
	}
	return "FAIL"
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func indent(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > 40 {
		lines = lines[len(lines)-40:]
	}
	return "    " + strings.Join(lines, "\n    ")
}

func targetPaths(targets []Target) []string {
	paths := make([]string, len(targets))
	for i, t := range targets {
		paths[i] = t.Package
	}
	return paths
}

const wallsFile = "walls.json"

func loadWalls(cacheDir string) map[string]int64 {
	walls := map[string]int64{}
	if data, err := os.ReadFile(filepath.Join(cacheDir, wallsFile)); err == nil {
		_ = json.Unmarshal(data, &walls)
	}
	return walls
}

func saveWalls(cacheDir string, walls map[string]int64, run RunStats) {
	for _, p := range run.Packages {
		if !p.Failed && p.WallMS > 0 {
			walls[p.Package] = p.WallMS
		}
	}
	if data, err := json.Marshal(walls); err == nil {
		_ = os.WriteFile(filepath.Join(cacheDir, wallsFile), data, 0o644)
	}
}

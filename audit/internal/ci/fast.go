package ci

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/internal/selecttest"
)

const (
	fastFile      = "fast.json"
	learnAboveMS  = 3000
	paybackFactor = 2
	engageMinSave = 1500
	engageMaxFrac = 0.5
)

type fastState struct {
	FullMS     int64   `json:"full_ms"`
	PlanMS     int64   `json:"plan_ms"`
	OverheadMS int64   `json:"build_overhead_ms"`
	Skipped    float64 `json:"skipped_fraction"`
}

func loadFast(cacheDir string) fastState {
	var st fastState
	if data, err := os.ReadFile(filepath.Join(cacheDir, fastFile)); err == nil {
		_ = json.Unmarshal(data, &st)
	}
	return st
}

func storeFast(cacheDir string, st fastState) {
	if data, err := json.Marshal(st); err == nil {
		_ = os.MkdirAll(cacheDir, 0o755)
		_ = os.WriteFile(filepath.Join(cacheDir, fastFile), data, 0o644)
	}
}

func saveFull(cacheDir string, fullMS int64) {
	st := loadFast(cacheDir)
	st.FullMS = fullMS
	storeFast(cacheDir, st)
}

func savePipeline(cacheDir string, plan Plan, run RunStats, build BuildStats) {
	st := loadFast(cacheDir)
	st.PlanMS, st.OverheadMS, st.Skipped = plan.PlanMS, max(build.WallMS, run.VetMS), skippedFraction(plan)
	storeFast(cacheDir, st)
}

func skippedFraction(plan Plan) float64 {
	switch {
	case plan.Mode == ModeNone:
		return 1
	case plan.Total > 0:
		return 1 - float64(plan.Selected)/float64(plan.Total)
	case plan.Packages > 0:
		return 1 - float64(len(plan.Targets))/float64(plan.Packages)
	}
	return 0
}

func fastReason(opts Options) (string, bool) {
	reason, fast, _ := fastDecision(opts)
	return reason, fast
}

func fastDecision(opts Options) (reason string, fast, byHistory bool) {
	if opts.NoFast {
		return "", false, false
	}
	if opts.Full {
		return "whole suite requested", true, false
	}
	if c := chooseRunner(opts); c.name == runnerVxtest {
		return "vxtest result cache is warm; vxtest decides what reruns", true, false
	}
	if opts.Base == "" {
		return "no base to diff against", true, false
	}
	st := loadFast(opts.CacheDir)
	if st.FullMS == 0 {
		return "no run of the whole suite recorded yet", true, false
	}
	if st.PlanMS == 0 && st.OverheadMS == 0 {
		if st.FullMS > learnAboveMS {
			return "", false, false
		}
		return "no pipeline run recorded; go test is the baseline", true, true
	}
	saving := float64(st.FullMS) * st.Skipped
	cost := float64(st.PlanMS + st.OverheadMS)
	if saving > paybackFactor*cost {
		return "", false, false
	}
	return sprintf("predicted saving %.0fms does not exceed %dx the pipeline cost %.0fms", saving, paybackFactor, cost), true, true
}

func fastPlan(ctx context.Context, opts Options, reason string) Plan {
	start := opts.Now()
	plan := Plan{Base: opts.Base, Mode: ModeFull, Reason: reason, Fast: true, Targets: []Target{}, Files: []string{}}
	if opts.Base != "" {
		if out, err := goGit(ctx, opts, "diff", "--name-only", opts.Base); err == nil {
			for _, f := range strings.Split(strings.TrimSpace(string(out)), "\n") {
				if f != "" {
					plan.Files = append(plan.Files, f)
				}
			}
		}
	}
	plan.PlanMS = opts.Now().Sub(start).Milliseconds()
	return plan
}

func patternPlan(opts Options) Plan {
	patterns := opts.Patterns
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	plan := Plan{Mode: ModeFull, Targets: []Target{}}
	for _, p := range patterns {
		plan.Targets = append(plan.Targets, Target{Package: p})
	}
	return plan
}

// ListTested lists the packages with tests of the module, for the stages that need their directories after a fast run.
func ListTested(ctx context.Context, opts Options) ([]golist.Package, error) {
	lst, err := load(ctx, opts)
	if err != nil {
		return nil, err
	}
	return lst.tested, nil
}

func engageByDiff(opts Options, files []string) (string, bool) {
	st := loadFast(opts.CacheDir)
	if st.FullMS == 0 || len(files) == 0 {
		return "", false
	}
	m, err := selecttest.Load(MapPath(opts.CacheDir))
	if err != nil {
		return "", false
	}
	changed := map[string]bool{}
	for _, f := range files {
		if !strings.HasSuffix(f, ".go") {
			return "", false
		}
		changed[f] = true
	}
	known := map[string]bool{}
	var total, touched int64
	for _, p := range m.Packages {
		for _, t := range p.Tests {
			net := max(t.WallMS-p.StartupMS, 0)
			total += net
			hit := false
			for _, b := range t.Blocks {
				known[b.File] = true
				if changed[b.File] {
					hit = true
				}
			}
			if hit {
				touched += net
			}
		}
	}
	for f := range changed {
		if !known[f] {
			return "", false
		}
	}
	if total == 0 {
		return "", false
	}
	frac := float64(touched) / float64(total)
	saving := float64(st.FullMS) * (1 - frac)
	if frac > engageMaxFrac || saving < engageMinSave {
		return "", false
	}
	return sprintf("the change touches %.0f%% of the suite by recorded time; saving about %.0fms", 100*frac, saving), true
}

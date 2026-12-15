package perf

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/versatile-sh/vxc/audit/internal/clock"
	"github.com/versatile-sh/vxc/audit/internal/procgroup"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/stats"
	"github.com/versatile-sh/vxc/audit/report"
)

const (
	defaultRuns   = 5
	alpha         = 0.05
	runTimeout    = 5 * time.Minute
	noGainNote    = "no measurable gain"
	minRunsForAny = 2
)

// ProveOptions tunes Prove: Runs is the number of timed runs per variant (default 5), Covering maps a finding position to the tests that cover it.
// When Covering is nil the whole test binary of the package runs.
type ProveOptions struct {
	Runs     int
	Covering func(file string, line int) []report.TestRef
}

// Proof is the measured effect of one patch: median wall time of the covering tests before and after, and whether the tests still pass.
type Proof struct {
	Rule        string  `json:"rule"`
	File        string  `json:"file"`
	Line        int     `json:"line"`
	BeforeMS    float64 `json:"before_ms"`
	AfterMS     float64 `json:"after_ms"`
	Runs        int     `json:"runs"`
	P           float64 `json:"p"`
	Significant bool    `json:"significant"`
	TestsPass   bool    `json:"tests_pass"`
	Note        string  `json:"note,omitempty"`
}

var provable = []string{ruleCompilePerCall.id, ruleLiteralRegexp.id, ruleWalkLstat.id}

// Prove applies the patch of each provable finding through a go build overlay, never touching the files on disk, and times the covering tests with and without it.
// Before and after runs alternate to cancel drift; a result that is not significant is reported as no measurable gain, never as a speed-up.
func Prove(ctx context.Context, root string, findings []report.Finding, opts ProveOptions) ([]Proof, error) {
	if opts.Runs <= 0 {
		opts.Runs = defaultRuns
	}
	var proofs []Proof
	var base baseline
	defer base.discard()
	for _, f := range findings {
		if f.Fix == nil || f.Fix.Patch == "" || !slices.Contains(provable, f.Rule) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return proofs, err
		}
		p := Proof{Rule: f.Rule, File: f.File, Line: f.Line}
		if err := proveOne(ctx, &p, root, f, opts, &base); err != nil {
			if ctx.Err() != nil {
				return proofs, ctx.Err()
			}
			p.Note = err.Error()
		}
		proofs = append(proofs, p)
	}
	return proofs, nil
}

func proveOne(ctx context.Context, p *Proof, root string, f report.Finding, opts ProveOptions, base *baseline) error {
	abs, err := filepath.Abs(filepath.Join(root, filepath.FromSlash(f.File)))
	if err != nil {
		return err
	}
	run, err := testArgs(f, opts)
	if err != nil {
		return err
	}
	src, err := os.ReadFile(abs)
	if err != nil {
		return fmt.Errorf("read %s: %w", f.File, err)
	}
	patched, err := applyPatch(string(src), f.Fix.Patch)
	if err != nil {
		return fmt.Errorf("patch does not apply: %w", err)
	}
	tmp, err := os.MkdirTemp("", "vxaudit-perf-")
	if err != nil {
		return fmt.Errorf("temp dir: %w", err)
	}
	defer os.RemoveAll(tmp)
	before, after, err := buildPair(ctx, base, abs, patched, tmp)
	if err != nil {
		return err
	}
	measured, err := measure(ctx, *p, filepath.Dir(abs), before, after, run, opts.Runs)
	*p = measured
	return err
}

func testArgs(f report.Finding, opts ProveOptions) ([]string, error) {
	args := []string{"-test.count=1"}
	if opts.Covering == nil {
		return args, nil
	}
	refs := opts.Covering(f.File, f.Line)
	if len(refs) == 0 {
		return nil, errors.New("no test covers this line")
	}
	names := make([]string, 0, len(refs))
	for _, r := range refs {
		names = append(names, regexp.QuoteMeta(r.Name))
	}
	slices.Sort(names)
	names = slices.Compact(names)
	return append(args, "-test.run=^("+strings.Join(names, "|")+")$"), nil
}

type baseline struct {
	tmp string
	dir string
}

func (b *baseline) discard() {
	if b.tmp != "" {
		os.RemoveAll(b.tmp)
	}
	*b = baseline{}
}

func (b *baseline) build(ctx context.Context, dir string) (string, error) {
	if b.dir != dir {
		b.discard()
		tmp, err := os.MkdirTemp("", "vxaudit-perf-")
		if err != nil {
			return "", fmt.Errorf("temp dir: %w", err)
		}
		b.tmp = tmp
		if out, err := goTestC(ctx, dir, filepath.Join(tmp, "before.test"), ""); err != nil {
			return "", fmt.Errorf("baseline build failed: %w: %s", err, tail(out))
		}
		b.dir = dir
	}
	return filepath.Join(b.tmp, "before.test"), nil
}

func buildPair(ctx context.Context, base *baseline, abs, patched, tmp string) (string, string, error) {
	changed := filepath.Join(tmp, "patched.go.txt")
	if err := os.WriteFile(changed, []byte(patched), 0o600); err != nil {
		return "", "", fmt.Errorf("write patched file: %w", err)
	}
	data, err := json.Marshal(struct{ Replace map[string]string }{map[string]string{abs: changed}})
	if err != nil {
		return "", "", fmt.Errorf("overlay: %w", err)
	}
	overlay := filepath.Join(tmp, "overlay.json")
	if err := os.WriteFile(overlay, data, 0o600); err != nil {
		return "", "", fmt.Errorf("write overlay: %w", err)
	}
	dir, after := filepath.Dir(abs), filepath.Join(tmp, "after.test")
	before, err := base.build(ctx, dir)
	if err != nil {
		return "", "", err
	}
	if out, err := goTestC(ctx, dir, after, overlay); err != nil {
		return "", "", fmt.Errorf("patched build failed: %w: %s", err, tail(out))
	}
	return before, after, nil
}

func goTestC(ctx context.Context, dir, out, overlay string) ([]byte, error) {
	args := []string{"test", "-c", "-o", out}
	if overlay != "" {
		args = append(args, "-overlay", overlay)
	}
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = dir
	return cmd.CombinedOutput()
}

func tail(out []byte) string {
	s := strings.TrimSpace(string(out))
	if len(s) > 400 {
		s = s[len(s)-400:]
	}
	return s
}

type sample struct {
	ms   float64
	pass bool
}

func runBinary(ctx context.Context, dir, bin string, args []string) (sample, error) {
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	procgroup.Isolate(cmd)
	clk := clock.From(ctx)
	start := clk.Now()
	err := cmd.Run()
	elapsed := float64(clk.Since(start)) / float64(time.Millisecond)
	if ctx.Err() != nil {
		return sample{}, ctx.Err()
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return sample{}, fmt.Errorf("run test binary: %w", err)
	}
	return sample{ms: elapsed, pass: err == nil}, nil
}

func measure(ctx context.Context, p Proof, dir, before, after string, args []string, runs int) (Proof, error) {
	warmB, err := runBinary(ctx, dir, before, args)
	if err != nil {
		return p, err
	}
	if !warmB.pass {
		p.Note = "tests fail without the patch: nothing to compare"
		return p, nil
	}
	if _, err := runBinary(ctx, dir, after, args); err != nil {
		return p, err
	}
	var bs, as []float64
	pass := true
	for i := range runs {
		order := []string{before, after}
		if i%2 == 1 {
			order = []string{after, before}
		}
		for _, bin := range order {
			s, err := runBinary(ctx, dir, bin, args)
			if err != nil {
				return p, err
			}
			if bin == before {
				bs = append(bs, s.ms)
			} else {
				as = append(as, s.ms)
				pass = pass && s.pass
			}
		}
	}
	return summarize(p, bs, as, pass), nil
}

func summarize(p Proof, bs, as []float64, pass bool) Proof {
	p.Runs = len(bs)
	p.BeforeMS, p.AfterMS = stats.Median(bs), stats.Median(as)
	p.P = stats.MannWhitneyP(bs, as)
	p.Significant = len(bs) >= minRunsForAny && p.P < alpha
	p.TestsPass = pass
	switch {
	case !pass:
		p.Note = "tests fail with the patch"
	case !p.Significant:
		p.Note = noGainNote
	case p.AfterMS < p.BeforeMS:
		p.Note = fmt.Sprintf("faster by %.0f%% (median %.1f ms to %.1f ms)", 100*(1-p.AfterMS/p.BeforeMS), p.BeforeMS, p.AfterMS)
	default:
		p.Note = "patched version is slower"
	}
	return p
}

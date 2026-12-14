package prof

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// OutputVersion is the schema version of Output.
const OutputVersion = 1

const (
	// ModeLabeled is one process per package split by pprof labels.
	ModeLabeled = "labeled"
	// ModeIsolated is one process per test.
	ModeIsolated = "isolated"
)

const (
	prettyTop = 5
	aiLegend  = "# vxprof ai v1 k=kind t=test fn=function f=file:line cpu=ms alloc=bytes calls=n total=ms g=gain_pct p=p-value"
)

// Output is the JSON document of one vxprof run.
type Output struct {
	Version    int             `json:"version"`
	Tool       string          `json:"tool"`
	Mode       string          `json:"mode,omitempty"`
	Note       string          `json:"note,omitempty"`
	Tests      []*TestProfile  `json:"tests,omitempty"`
	Shared     []*TestProfile  `json:"shared,omitempty"`
	Probes     []ProbeResult   `json:"probes,omitempty"`
	Causal     []CausalResult  `json:"causal,omitempty"`
	Verdicts   []Verdict       `json:"verdicts,omitempty"`
	Benchmarks []BenchResult   `json:"benchmarks,omitempty"`
	Gate       *Tolerance      `json:"gate,omitempty"`
	Totals     *Totals         `json:"totals,omitempty"`
	Timings    []PackageTiming `json:"timings,omitempty"`

	top int
}

// NewOutput starts an empty document.
func NewOutput() *Output { return &Output{Version: OutputVersion, Tool: "vxprof"} }

// WriteJSON writes the document as indented JSON.
func WriteJSON(w io.Writer, o *Output) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(o)
}

func nsMS(ns int64) float64 { return float64(ns) / 1e6 }

// WritePretty writes the terminal report for a developer.
func WritePretty(w io.Writer, o *Output) error {
	var b strings.Builder
	if o.Note != "" {
		fmt.Fprintf(&b, "note: %s\n", o.Note)
	}
	for _, t := range o.Tests {
		prettyTest(&b, t, o.Mode != ModeLabeled, o.topN())
	}
	for _, t := range o.Shared {
		prettyTest(&b, t, false, o.topN())
	}
	for _, p := range o.Probes {
		prettyProbe(&b, p)
	}
	for _, c := range o.Causal {
		prettyCausal(&b, c)
	}
	for _, bn := range o.Benchmarks {
		prettyBench(&b, bn)
	}
	prettyTotals(&b, o.Totals)
	prettyGate(&b, o.Gate)
	prettyVerdicts(&b, o.Verdicts)
	_, err := io.WriteString(w, b.String())
	return err
}

// Mode names how a tests run split the work: labeled (one process per package) or isolated (one process per test).
func (r *Result) Mode() string {
	if r.Isolated {
		return ModeIsolated
	}
	return ModeLabeled
}

func prettyTest(b *strings.Builder, t *TestProfile, alloc bool, top int) {
	state := "ok"
	if !t.Passed {
		state = "FAIL"
	}
	if alloc || t.AllocBytes > 0 {
		fmt.Fprintf(b, "%s [%s] wall %.1fms cpu %.1fms alloc %s\n", t.ID(), state, t.MedianWallMS(), nsMS(t.CPUNanos), humanBytes(t.AllocBytes))
	} else {
		fmt.Fprintf(b, "%s [%s] wall %.1fms cpu %.1fms\n", t.ID(), state, t.MedianWallMS(), nsMS(t.CPUNanos))
	}
	if t.AllocExactSkipped != "" {
		fmt.Fprintf(b, "  alloc %s\n", t.AllocExactSkipped)
	}
	if t.AllocCause != "" {
		fmt.Fprintf(b, "  alloc varies between runs (%s)\n", t.AllocCause)
	}
	if t.AllocVaries {
		fmt.Fprintf(b, "  alloc range %s..%s over %d runs\n", humanBytes(t.AllocBytes), humanBytes(t.AllocBytesMax), t.AllocRuns)
	}
	if t.AllocStableVaries {
		fmt.Fprintf(b, "  alloc stable varies (%s)\n", t.AllocStableCause)
	} else if t.AllocTiming != "" {
		fmt.Fprintf(b, "  alloc depends on scheduling or the clock at %s\n", t.AllocTiming)
	}
	if t.AllocNative != nil {
		fmt.Fprintf(b, "  %s\n", t.AllocNative)
	}
	if t.AllocHarnessBytes > 0 {
		fmt.Fprintf(b, "  alloc harness %s outside the total\n", humanBytes(t.AllocHarnessBytes))
	}
	for _, s := range headOf(t.AllocStacks, top) {
		fmt.Fprintf(b, "  alloc stack %9s %6d objs  %s\n", humanBytes(s.Bytes), s.Objects, s.Stack)
	}
	for _, s := range headOf(t.TopCPU, top) {
		fmt.Fprintf(b, "  cpu   flat %8.1fms cum %8.1fms  %s\n", nsMS(s.Flat), nsMS(s.Cum), s.Name)
	}
	for _, s := range headOf(t.TopAlloc, top) {
		fmt.Fprintf(b, "  alloc flat %9s cum %9s  %s\n", humanBytes(s.Flat), humanBytes(s.Cum), s.Name)
	}
	prettyBlock(b, t)
}

func prettyProbe(b *strings.Builder, p ProbeResult) {
	fmt.Fprintf(b, "%s probes: base %.1fms probed %.1fms overhead %.1f%% (median of %d)\n", p.Package, p.BaseMS, p.ProbedMS, p.OverheadPct, p.Runs)
	for _, f := range headOf(p.Funcs, 20) {
		fmt.Fprintf(b, "  calls %10d total %9.3fms  %s (%s:%d)\n", f.Calls, nsMS(f.TotalNS), f.Name, f.File, f.Line)
	}
}

func headOf[T any](s []T, n int) []T {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func prettyCausal(b *strings.Builder, c CausalResult) {
	fmt.Fprintf(b, "%s causal (%s): if the function were %.0f%% faster (%d runs per side)\n", c.Package, CausalNote, c.Speedup*100, c.Runs)
	for _, e := range c.Effects {
		mark := "n.s."
		if e.Significant {
			mark = "sig"
		}
		if e.Unstable {
			mark = fmt.Sprintf("unstable (spread +-%.1f%%)", e.SpreadPct)
		}
		fmt.Fprintf(b, "  %5.1f%% gain  p=%.3f %s  share %4.1f%% coverage %3.0f%% realization %.2f  %s (%s:%d)\n", e.GainPct, e.P, mark, e.SharePct, e.Coverage*100, e.Realization, e.Func, e.File, e.Line)
	}
}

func prettyGate(b *strings.Builder, g *Tolerance) {
	if g != nil {
		fmt.Fprintf(b, "gate: wall +%.0f%% and %.1fms, alloc +%.0f%% and %s\n", g.Wall*100, g.WallFloorMS, g.Alloc*100, humanBytes(int64(g.AllocFloorBytes)))
	}
}

func prettyVerdicts(b *strings.Builder, vs []Verdict) {
	for _, v := range vs {
		if !v.Regression && !v.Improvement {
			continue
		}
		word := "REGRESSION"
		if v.Improvement {
			word = "improved"
		}
		fmt.Fprintf(b, "%s %s %s %.1f -> %.1f (%+.1f%%, p=%.3f)\n", word, v.Test, v.Metric, v.Base, v.Now, v.DeltaPct, v.P)
	}
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1fMiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1fKiB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%dB", n)
}

func aiValue(v string) string {
	if strings.ContainsAny(v, " \t\"\n") {
		return strconv.Quote(v)
	}
	return v
}

// WriteAI writes the lowest-token handoff for an AI agent: a legend line, then one key=value line per item.
func WriteAI(w io.Writer, o *Output) error {
	var b strings.Builder
	b.WriteString(aiLegend + "\n")
	for _, t := range slices.Concat(o.Tests, o.Shared) {
		if o.Mode == ModeLabeled && t.AllocBytes == 0 {
			fmt.Fprintf(&b, "k=test t=%s cpu=%.1f wall=%.1f\n", aiValue(t.ID()), nsMS(t.CPUNanos), t.MedianWallMS())
		} else {
			fmt.Fprintf(&b, "k=test t=%s cpu=%.1f alloc=%d wall=%.1f\n", aiValue(t.ID()), nsMS(t.CPUNanos), t.AllocBytes, t.MedianWallMS())
		}
		for _, s := range headOf(t.TopCPU, prettyTop) {
			fmt.Fprintf(&b, "k=cpu t=%s fn=%s cpu=%.1f cum=%.1f\n", aiValue(t.ID()), aiValue(s.Name), nsMS(s.Flat), nsMS(s.Cum))
		}
		aiBlock(&b, t)
	}
	for _, p := range o.Probes {
		fmt.Fprintf(&b, "k=probe-cost overhead=%.1f%%\n", p.OverheadPct)
		for _, f := range headOf(p.Funcs, 20) {
			fmt.Fprintf(&b, "k=probe fn=%s f=%s calls=%d total=%.3f\n", aiValue(f.Name), aiValue(fmt.Sprintf("%s:%d", f.File, f.Line)), f.Calls, nsMS(f.TotalNS))
		}
	}
	for _, c := range o.Causal {
		b.WriteString("k=causal-note ranking-only\n")
		for _, e := range c.Effects {
			fmt.Fprintf(&b, "k=causal fn=%s f=%s g=%.1f p=%.3f sig=%t\n", aiValue(e.Func), aiValue(fmt.Sprintf("%s:%d", e.File, e.Line)), e.GainPct, e.P, e.Significant)
		}
	}
	for _, bn := range o.Benchmarks {
		aiBench(&b, bn)
	}
	if g := o.Gate; g != nil {
		fmt.Fprintf(&b, "k=gate tol_wall=%.2f floor_wall_ms=%.1f tol_alloc=%.2f floor_alloc_bytes=%.0f\n", g.Wall, g.WallFloorMS, g.Alloc, g.AllocFloorBytes)
	}
	if t := o.Totals; t != nil {
		fmt.Fprintf(&b, "k=totals tests=%d failed=%d cpu=%.1f alloc=%d wall=%.1f regressions=%d\n", t.Tests, t.Failed, t.CPUMS, t.AllocBytes, t.WallMS, t.Regressions)
	}
	for _, v := range o.Verdicts {
		if v.Regression || v.Improvement {
			fmt.Fprintf(&b, "k=budget t=%s m=%s base=%.1f now=%.1f d=%+.1f%% p=%.3f regression=%t\n", aiValue(v.Test), v.Metric, v.Base, v.Now, v.DeltaPct, v.P, v.Regression)
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

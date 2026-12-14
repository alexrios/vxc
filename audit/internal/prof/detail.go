package prof

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/audit/report"
)

// Totals are the counts a summary keeps in place of the per-item lists.
type Totals struct {
	Tests       int     `json:"tests"`
	Failed      int     `json:"failed"`
	WallMS      float64 `json:"wall_ms"`
	CPUMS       float64 `json:"cpu_ms"`
	AllocBytes  int64   `json:"alloc_bytes"`
	Probes      int     `json:"probes,omitempty"`
	Benchmarks  int     `json:"benchmarks,omitempty"`
	Regressions int     `json:"regressions"`
}

// Apply returns o trimmed to the detail level: summary keeps the totals, the gate and the verdicts, normal is o itself, full lists every kept function.
func (o *Output) Apply(opts report.RenderOptions) *Output {
	switch opts.Detail {
	case report.DetailSummary:
		out := *o
		out.Totals = o.totals()
		out.Tests, out.Shared, out.Probes, out.Causal, out.Benchmarks = nil, nil, nil, nil, nil
		return &out
	case report.DetailFull:
		out := *o
		out.top = -1
		return &out
	}
	return o
}

func (o *Output) topN() int {
	if o.top < 0 {
		return 1 << 30
	}
	return prettyTop
}

func (o *Output) totals() *Totals {
	t := &Totals{Probes: len(o.Probes), Benchmarks: len(o.Benchmarks)}
	for _, p := range slices.Concat(o.Tests, o.Shared) {
		t.Tests++
		if !p.Passed {
			t.Failed++
		}
		t.WallMS += p.MedianWallMS()
		t.CPUMS += nsMS(p.CPUNanos)
		t.AllocBytes += p.AllocBytes
	}
	for _, v := range o.Verdicts {
		if v.Regression {
			t.Regressions++
		}
	}
	return t
}

func prettyTotals(b *strings.Builder, t *Totals) {
	if t == nil {
		return
	}
	fmt.Fprintf(b, "tests %d failed %d wall %.1fms cpu %.1fms alloc %s probes %d benchmarks %d regressions %d\n", t.Tests, t.Failed, t.WallMS, t.CPUMS, humanBytes(t.AllocBytes), t.Probes, t.Benchmarks, t.Regressions)
}

// WriteQuiet writes one line for scripts: the totals of the run.
func WriteQuiet(w io.Writer, o *Output) error {
	t := o.totals()
	_, err := fmt.Fprintf(w, "tests %d failed %d wall %.1fms cpu %.1fms alloc %d regressions %d\n", t.Tests, t.Failed, t.WallMS, t.CPUMS, t.AllocBytes, t.Regressions)
	return err
}

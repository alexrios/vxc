package selecttest

import (
	"fmt"
	"sort"
	"strings"
)

// Summarize renders the measurement as Markdown: the CI-time cut per way of running the suite and the misses per lever set.
func Summarize(name string, m Measurement) string {
	var ok []CommitResult
	skipped := 0
	for _, c := range m.Commits {
		if c.Skipped != "" || len(c.Configs) == 0 {
			skipped++
			continue
		}
		ok = append(ok, c)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "### %s: %d commits measured, %d skipped\n\n", name, len(ok), skipped)
	b.WriteString("| run | median cut | p90 cut | p10 cut | pooled cut |\n|---|---|---|---|---|\n")
	for _, row := range []struct {
		label string
		pick  func(CommitResult) []int64
	}{
		{"policy (gated select, never selected when it cannot pay)", func(c CommitResult) []int64 { return c.PolicyMS }},
		{"package level", func(c CommitResult) []int64 { return c.PkgMS }},
		{"test level", func(c CommitResult) []int64 { return c.RunMS }},
		{"test level + prune", func(c CommitResult) []int64 { return c.PruneMS }},
	} {
		cuts, full, got := cutsOf(ok, row.pick)
		if len(cuts) == 0 {
			continue
		}
		fmt.Fprintf(&b, "| %s | %.1f%% | %.1f%% | %.1f%% | %.1f%% |\n", row.label, 100*percentile(cuts, 0.5), 100*percentile(cuts, 0.9), 100*percentile(cuts, 0.1), 100*(1-got/full))
	}
	b.WriteString("\n| levers | median selected | misses | fallbacks | median select ms |\n|---|---|---|---|---|\n")
	for i := range configNames(ok) {
		var frac, ms []float64
		misses, fallbacks := 0, 0
		for _, c := range ok {
			cr := c.Configs[i]
			if cr.Total > 0 {
				frac = append(frac, float64(cr.Selected)/float64(cr.Total))
			}
			ms = append(ms, float64(cr.SelectMS))
			misses += len(cr.Misses)
			if cr.Fallback != "" {
				fallbacks++
			}
		}
		fmt.Fprintf(&b, "| %s | %.1f%% | %d | %d | %.0f |\n", configNames(ok)[i], 100*percentile(frac, 0.5), misses, fallbacks, percentile(ms, 0.5))
	}
	runMiss, runExtra, pruneMiss, flaky, diff := 0, 0, 0, 0, 0
	for _, c := range ok {
		runMiss += len(c.RunMisses)
		runExtra += len(c.RunExtra)
		pruneMiss += len(c.PruneMisses)
		flaky += c.Flaky
		diff += c.Diff
	}
	fmt.Fprintf(&b, "\nchanged outcomes %d, flaky excluded %d, selected-run misses %d, selected-run extra failures %d, prune misses %d\n", diff, flaky, runMiss, runExtra, pruneMiss)
	return b.String()
}

func configNames(ok []CommitResult) []string {
	if len(ok) == 0 {
		return nil
	}
	names := make([]string, 0, len(ok[0].Configs))
	for _, c := range ok[0].Configs {
		names = append(names, c.Levers)
	}
	return names
}

func cutsOf(ok []CommitResult, pick func(CommitResult) []int64) ([]float64, float64, float64) {
	var cuts []float64
	var full, got float64
	for _, c := range ok {
		f, g := medianMS(c.FullMS), medianMS(pick(c))
		if f <= 0 || len(pick(c)) == 0 {
			continue
		}
		cuts = append(cuts, 1-g/f)
		full += f
		got += g
	}
	return cuts, full, got
}

func medianMS(v []int64) float64 {
	f := make([]float64, len(v))
	for i, x := range v {
		f[i] = float64(x)
	}
	return percentile(f, 0.5)
}

func percentile(v []float64, p float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	idx := p * float64(len(s)-1)
	lo := int(idx)
	if lo+1 >= len(s) {
		return s[lo]
	}
	return s[lo] + (idx-float64(lo))*(s[lo+1]-s[lo])
}

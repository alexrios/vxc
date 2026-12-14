package ci

import (
	"fmt"
	"sort"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/selecttest"
)

// SummarizeReplay renders the CI wall against plain go test over the measured commits: median, p90 and pooled, and every miss.
func SummarizeReplay(name string, m selecttest.Measurement) string {
	var ok []selecttest.CommitResult
	for _, c := range m.Commits {
		if c.Skipped == "" && len(c.CIMS) > 0 && len(c.FullMS) > 0 {
			ok = append(ok, c)
		}
	}
	var full, got, ratio []float64
	var plan, build, run, vet []float64
	modes := map[string]int{}
	var sumFull, sumGot, sumForced float64
	var forced, forcedRatio []float64
	var fplan, fbuild, frun, fkey []float64
	fmodes := map[string]int{}
	var fmisses, funseen, fextra []string
	var misses, extra, unseen []string
	changed := 0
	for _, c := range ok {
		f, g := median(c.FullMS), median(c.CIMS)
		full, got = append(full, f), append(got, g)
		if f > 0 {
			ratio = append(ratio, g/f)
		}
		for _, st := range c.CIStages {
			plan, build = append(plan, float64(st.PlanMS)), append(build, float64(st.BuildMS))
			run, vet = append(run, float64(st.RunMS)), append(vet, float64(st.VetMS))
			modes[st.Mode]++
		}
		if len(c.ForcedMS) > 0 {
			fg := median(c.ForcedMS)
			forced = append(forced, fg)
			sumForced += fg
			if f > 0 {
				forcedRatio = append(forcedRatio, fg/f)
			}
			for _, st := range c.ForcedStages {
				fplan, fbuild, frun = append(fplan, float64(st.PlanMS)), append(fbuild, float64(st.BuildMS)), append(frun, float64(st.RunMS))
				fkey = append(fkey, float64(st.KeyMS))
				fmodes[st.Mode]++
			}
			for _, x := range c.ForcedMisses {
				fmisses = append(fmisses, c.SHA[:10]+" "+x)
			}
			for _, x := range c.ForcedUnseen {
				funseen = append(funseen, c.SHA[:10]+" "+x)
			}
			for _, x := range c.ForcedExtra {
				fextra = append(fextra, c.SHA[:10]+" "+x)
			}
		}
		sumFull += f
		sumGot += g
		changed += c.Diff
		for _, s := range c.CIMisses {
			misses = append(misses, c.SHA[:10]+" "+s)
		}
		for _, s := range c.CIUnseen {
			unseen = append(unseen, c.SHA[:10]+" "+s)
		}
		for _, s := range c.CIExtra {
			extra = append(extra, c.SHA[:10]+" "+s)
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "### %s: %d commits measured, %d skipped\n\n", name, len(ok), len(m.Commits)-len(ok))
	b.WriteString("| | median ms | p90 ms | pooled ms |\n|---|---|---|---|\n")
	fmt.Fprintf(&b, "| go test ./... | %.0f | %.0f | %.0f |\n", percentile(full, 0.5), percentile(full, 0.9), sumFull)
	fmt.Fprintf(&b, "| vxaudit ci | %.0f | %.0f | %.0f |\n", percentile(got, 0.5), percentile(got, 0.9), sumGot)
	if len(forced) > 0 {
		fmt.Fprintf(&b, "| vxaudit ci, selection forced | %.0f | %.0f | %.0f |\n", percentile(forced, 0.5), percentile(forced, 0.9), sumForced)
	}
	pooled := 0.0
	if sumFull > 0 {
		pooled = 1 - sumGot/sumFull
	}
	fmt.Fprintf(&b, "\nwall cut: median %.1f%%, p90 wall %.1f%%, pooled %.1f%%\n", 100*(1-percentile(ratio, 0.5)), 100*(1-percentile(ratio, 0.9)), 100*pooled)
	if len(plan) > 0 {
		fmt.Fprintf(&b, "stages, median ms per run: plan %.0f, build %.0f, run %.0f, vet %.0f (beside build and run); modes %s\n", percentile(plan, 0.5), percentile(build, 0.5), percentile(run, 0.5), percentile(vet, 0.5), formatModes(modes))
	}
	fmt.Fprintf(&b, "changed outcomes %d, misses %d, unseen steady failures %d, extra failures %d\n", changed, len(misses), len(unseen), len(extra))
	if len(forced) > 0 {
		fp := 0.0
		if sumFull > 0 {
			fp = 1 - sumForced/sumFull
		}
		fmt.Fprintf(&b, "forced selection: wall cut median %.1f%%, pooled %.1f%%; stages, median ms per run: plan %.0f, build %.0f (keys %.0f), run %.0f; modes %s\n", 100*(1-percentile(forcedRatio, 0.5)), 100*fp, percentile(fplan, 0.5), percentile(fbuild, 0.5), percentile(fkey, 0.5), percentile(frun, 0.5), formatModes(fmodes))
		fmt.Fprintf(&b, "forced selection: misses %d, unseen steady failures %d, extra failures %d\n", len(fmisses), len(funseen), len(fextra))
		for _, x := range fmisses {
			fmt.Fprintf(&b, "FMISS %s\n", x)
		}
		for _, x := range funseen {
			fmt.Fprintf(&b, "FUNSEEN %s\n", x)
		}
		for _, x := range fextra {
			fmt.Fprintf(&b, "FEXTRA %s\n", x)
		}
	}
	for _, s := range misses {
		fmt.Fprintf(&b, "MISS %s\n", s)
	}
	for _, s := range unseen {
		fmt.Fprintf(&b, "UNSEEN %s\n", s)
	}
	for _, s := range extra {
		fmt.Fprintf(&b, "EXTRA %s\n", s)
	}
	return b.String()
}

func median(v []int64) float64 {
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

func formatModes(m map[string]int) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s %d", k, m[k])
	}
	return strings.Join(parts, ", ")
}

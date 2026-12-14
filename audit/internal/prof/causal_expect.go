package prof

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/stats"
)

const methodExpect = "expect"

// Expectation is the measured change of one patched call tree: the speedup of its cumulative CPU time and the fraction of all allocated bytes it stopped allocating.
type Expectation struct {
	Pattern string
	Speedup float64
	Removed float64
}

// ParseExpectation reads "REGEXP=SPEEDUP" or "REGEXP=SPEEDUP:REMOVED", both fractions in [0,1].
func ParseExpectation(s string) (Expectation, error) {
	i := strings.LastIndex(s, "=")
	if i <= 0 || i == len(s)-1 {
		return Expectation{}, fmt.Errorf("expectation %q: want REGEXP=SPEEDUP[:REMOVED]", s)
	}
	e := Expectation{Pattern: s[:i]}
	if _, err := regexp.Compile(e.Pattern); err != nil {
		return Expectation{}, fmt.Errorf("expectation %q: %w", s, err)
	}
	num, rest, _ := strings.Cut(s[i+1:], ":")
	var err error
	if e.Speedup, err = strconv.ParseFloat(num, 64); err != nil || e.Speedup < 0 || e.Speedup > 1 {
		return Expectation{}, fmt.Errorf("expectation %q: speedup must be a fraction in [0,1]", s)
	}
	if rest != "" {
		if e.Removed, err = strconv.ParseFloat(rest, 64); err != nil || e.Removed < 0 || e.Removed > 1 {
			return Expectation{}, fmt.Errorf("expectation %q: removed allocation must be a fraction in [0,1]", s)
		}
	}
	return e, nil
}

type runStat struct {
	own, alloc owners
}

func pooled(runs []runStat) (owners, owners) {
	n := int64(max(1, len(runs)))
	own := owners{owned: map[string]int64{}, cum: map[string]int64{}}
	alloc := owners{owned: map[string]int64{}, cum: map[string]int64{}}
	for _, r := range runs {
		for _, p := range []struct{ dst, src *owners }{{&own, &r.own}, {&alloc, &r.alloc}} {
			p.dst.total += p.src.total
			p.dst.gc += p.src.gc
			for k, v := range p.src.owned {
				p.dst.owned[k] += v
			}
			for k, v := range p.src.cum {
				p.dst.cum[k] += v
			}
		}
	}
	for _, o := range []*owners{&own, &alloc} {
		o.total /= n
		o.gc /= n
		for k := range o.owned {
			o.owned[k] /= n
		}
		for k := range o.cum {
			o.cum[k] /= n
		}
	}
	return own, alloc
}

func (r *causalRun) statRuns() []runStat {
	if len(r.runs) > 0 {
		return r.runs
	}
	return []runStat{{own: r.own, alloc: r.alloc}}
}

func ratio(n, d int64) float64 {
	if d <= 0 {
		return 0
	}
	return float64(n) / float64(d)
}

func (r *causalRun) series(target string) (own, cum, gc, alloc []float64) {
	for _, st := range r.statRuns() {
		own = append(own, ratio(st.own.owned[target], st.own.total))
		cum = append(cum, ratio(st.own.cum[target], st.own.total))
		gc = append(gc, ratio(st.own.gc, st.own.total))
		alloc = append(alloc, ratio(st.alloc.owned[target], st.alloc.total))
	}
	return own, cum, gc, alloc
}

func halfRange(xs []float64) float64 {
	if len(xs) < 2 {
		return 0
	}
	return (slices.Max(xs) - slices.Min(xs)) / 2
}

func (r *causalRun) expectTargets(targets []string) []string {
	for _, x := range r.o.Expect {
		re, err := regexp.Compile(x.Pattern)
		if err != nil {
			continue
		}
		best := ""
		for n, v := range r.own.cum {
			if v > 0 && r.calls[n] > 0 && re.MatchString(n) && (best == "" || v > r.own.cum[best] || (v == r.own.cum[best] && n < best)) {
				best = n
			}
		}
		if best != "" && !slices.Contains(targets, best) {
			targets = append(targets, best)
		}
	}
	return targets
}

func (r *causalRun) applyExpectations(effects []Effect) []string {
	var unmatched []string
	for _, x := range r.o.Expect {
		re, err := regexp.Compile(x.Pattern)
		if err != nil {
			continue
		}
		pick := -1
		for i, e := range effects {
			if re.MatchString(e.Func) && (pick < 0 || e.CumSharePct > effects[pick].CumSharePct) {
				pick = i
			}
		}
		if pick < 0 {
			unmatched = append(unmatched, x.Pattern)
			continue
		}
		e := &effects[pick]
		_, cum, gc, _ := r.series(e.Func)
		gains := make([]float64, len(cum))
		for i := range cum {
			gains[i] = 100 * (cum[i]*x.Speedup + gc[i]*x.Removed)
		}
		e.Method, e.Significant = methodExpect, false
		e.ExpectedSpeedup, e.RemovedAlloc = x.Speedup, x.Removed
		e.GainPct = stats.Median(gains)
		e.SpreadPct = halfRange(gains)
		e.Unstable = e.SpreadPct > e.GainPct
	}
	return unmatched
}

func (r *causalRun) needsMoreProfiles() bool {
	own, _ := pooled(r.runs)
	probe := &causalRun{o: r.o, runs: r.runs, own: own}
	probe.calls = map[string]int64{}
	for n := range own.owned {
		probe.calls[n] = 1
	}
	names := probe.targets()
	for _, x := range r.o.Expect {
		if re, err := regexp.Compile(x.Pattern); err == nil {
			for n := range own.cum {
				if re.MatchString(n) {
					names = append(names, n)
				}
			}
		}
	}
	for _, n := range names {
		_, cum, gc, alloc := r.series(n)
		gains := make([]float64, len(cum))
		for i := range cum {
			gains[i] = cum[i] + gc[i]*alloc[i]
		}
		if m := stats.Median(gains); m > 0 && halfRange(gains) > moreRunsSpread*m {
			return true
		}
	}
	return false
}

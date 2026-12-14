package scale

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/audit/report"
)

const (
	minCount     = 64
	minCountGrow = 6.0
	maxOutExp    = 1.5
)

func median(v []int64) int64 {
	s := slices.Clone(v)
	slices.Sort(s)
	if len(s) == 0 {
		return 0
	}
	return s[len(s)/2]
}

func dur(ns int64) string {
	d := time.Duration(ns)
	switch {
	case d >= time.Second:
		return fmt.Sprintf("%.2fs", d.Seconds())
	case d >= time.Millisecond:
		return fmt.Sprintf("%.1fms", float64(d)/float64(time.Millisecond))
	}
	return fmt.Sprintf("%dus", d.Microseconds())
}

func timeFinding(c candidate, all []candidate, res result) *report.Finding {
	f, ok := bestFit(res.Sizes, res.Ns)
	if !ok {
		return nil
	}
	if outputIsQuadratic(res) {
		return nil
	}
	var rows []string
	for i, n := range res.Sizes {
		rows = append(rows, fmt.Sprintf("n=%d median %s min %s max %s", n, dur(median(res.Ns[i])), dur(slices.Min(res.Ns[i])), dur(slices.Max(res.Ns[i]))))
	}
	runs := len(res.Ns[0])
	what := "time grows as n"
	if c.accum {
		what = "the total time of n calls with distinct arguments grows as n"
	}
	proof := fmt.Sprintf("Scaling probe of %s: %s^%.2f (95%% CI %.2f to %.2f) over %d runs at each of %d sizes.\n%s", c.fn, what, f.Exp, f.Lo, f.Hi, runs, len(res.Sizes), strings.Join(rows, "\n"))
	if res.Stretch {
		proof += "\nThe middle line, token or element of each captured collection and string was stretched while its head and tail stayed fixed."
	}
	if res.Pair != "" {
		proof += "\nEach round calls the function n times, then " + res.Pair + " n times on the same receiver."
	}
	if res.Wide {
		proof += "\nEvery slice and map of the captured arguments was scaled together."
	}
	var others []string
	for _, o := range all {
		if o.fn == c.fn && o.site == nil && o.line != c.line {
			others = append(others, fmt.Sprintf("%s:%d", o.unit.rel, o.line))
		}
	}
	if len(others) > 0 {
		proof += "\nOther candidates in the same function: " + strings.Join(others, ", ")
	}
	msg := fmt.Sprintf("%s (measured: %s grows as n^%.2f)", c.rule.message, c.fn, f.Exp)
	return build(c, msg, proof)
}

func bestFit(sizes []int, ns [][]int64) (fit, bool) {
	f, ok := fitExponent(sizes, ns)
	if ok && proven(f) {
		return f, true
	}
	for _, k := range []int{4, 3} {
		if len(sizes) >= k+2 && len(ns) == len(sizes) {
			tail, tok := fitExponent(sizes[len(sizes)-k:], ns[len(ns)-k:])
			if tok && proven(tail) {
				return tail, true
			}
		}
	}
	return f, false
}

func outputIsQuadratic(res result) bool {
	for _, o := range res.Out {
		if o <= 0 {
			return false
		}
	}
	xs := make([]float64, 0, len(res.Sizes))
	ys := make([]float64, 0, len(res.Sizes))
	for i, n := range res.Sizes {
		xs = append(xs, lnInt(n))
		ys = append(ys, lnInt(res.Out[i]))
	}
	f, ok := regress(append(xs, xs...), append(ys, ys...))
	return ok && f.Exp >= maxOutExp
}

func countFinding(c candidate, site int, res result) *report.Finding {
	var counts []int
	for _, stats := range res.Hits {
		m := 0
		for _, s := range stats {
			if s.Site == site {
				m = s.Max
			}
		}
		counts = append(counts, m)
	}
	if len(counts) != len(res.Sizes) || counts[0] <= 0 || counts[len(counts)-1] < minCount {
		return nil
	}
	if float64(counts[len(counts)-1])/float64(counts[0]) < minCountGrow {
		return nil
	}
	var rows []string
	for i, n := range res.Sizes {
		rows = append(rows, fmt.Sprintf("n=%d: %d calls with identical arguments", n, counts[i]))
	}
	proof := fmt.Sprintf("Call count of %s inside %s, per call of the function: it runs %d times with identical arguments at n=%d and the count grows with n.\n%s", c.site.callee, c.fn, counts[len(counts)-1], res.Sizes[len(res.Sizes)-1], strings.Join(rows, "\n"))
	msg := fmt.Sprintf("%s (measured: %d identical calls of %s per call of %s at n=%d)", c.rule.message, counts[len(counts)-1], c.site.callee, c.fn, res.Sizes[len(res.Sizes)-1])
	return build(c, msg, proof)
}

func build(c candidate, msg, proof string) *report.Finding {
	prompt := fmt.Sprintf("In %s at line %d (%s): %s. Proof: %s. Fix: %s. Keep the behaviour identical and run the package tests.", c.unit.rel, c.line, c.rule.name, msg, strings.ReplaceAll(proof, "\n", "; "), c.rule.hint)
	return &report.Finding{
		Rule:     c.rule.id,
		Name:     c.rule.name,
		Severity: c.rule.severity,
		File:     c.unit.rel,
		Line:     c.line,
		Column:   c.col,
		Message:  msg,
		Hint:     c.rule.hint,
		Evidence: c.fn + ": " + c.snippet,
		Fix: &report.Fix{
			Explanation: strings.ToUpper(c.rule.why[:1]) + c.rule.why[1:] + ".\n" + proof,
			Prompt:      prompt,
		},
	}
}

func summary(res result) string {
	if len(res.Hits) > 0 {
		return fmt.Sprintf("counts at %d sizes", len(res.Hits))
	}
	f, ok := fitExponent(res.Sizes, res.Ns)
	if !ok {
		return "no fit"
	}
	return fmt.Sprintf("exponent %.2f (CI %.2f to %.2f) at n=%d..%d", f.Exp, f.Lo, f.Hi, res.Sizes[0], res.Sizes[len(res.Sizes)-1])
}

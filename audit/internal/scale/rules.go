package scale

import "github.com/versatile-sh/vxc/audit/report"

type rule struct {
	id       string
	name     string
	severity report.Severity
	message  string
	hint     string
	why      string
	doc      string
}

var (
	ruleNestedLoop = rule{
		id: "VXA210", name: "quadratic-nested-loop", severity: report.Warning,
		message: "nested loops over the same collection make the function quadratic in its input",
		hint:    "index the inner collection once in a map or set, or sort it and binary search, so the inner scan becomes a lookup",
		why:     "the inner loop visits the collection once per outer iteration, so doubling the input quadruples the time",
		doc:     "A loop nested in a loop over the same or a related collection, proven by timing the enclosing function at sizes n, 2n, 4n and 8n: reported only when the fitted exponent is at least 1.8 and its 95% confidence interval excludes 1.3.",
	}
	ruleLinearSearch = rule{
		id: "VXA211", name: "linear-search-in-loop", severity: report.Warning,
		message: "a linear search runs on every iteration of a loop",
		hint:    "build a map or set of the searched collection before the loop and look up in it",
		why:     "slices.Contains, slices.Index and a range-and-compare scan the whole slice for each iteration, so the loop is quadratic",
		doc:     "slices.Contains or Index, a contains-style helper, or a range-and-compare nested loop inside a loop, proven by the same scaling probe as VXA210.",
	}
	ruleGrownSearch = rule{
		id: "VXA212", name: "search-in-grown-slice", severity: report.Warning,
		message: "a slice grown with append is searched linearly in the same loop",
		hint:    "keep a map[T]struct{} next to the slice and test membership in the map",
		why:     "each iteration searches a slice that is one element longer than in the previous one, so the loop is quadratic",
		doc:     "append to a slice that the same loop then searches, proven by the same scaling probe as VXA210.",
	}
	ruleConcatLoop = rule{
		id: "VXA213", name: "string-concat-quadratic", severity: report.Warning,
		message: "string += in a loop copies the whole string on every iteration, and the probe shows quadratic growth",
		hint:    "append to a strings.Builder, call Grow when the size is known, and call String once after the loop",
		why:     "each concatenation allocates a new string and copies the previous one",
		doc:     "s += x or s = s + x in a loop where s is a string, proven by the same scaling probe as VXA210.",
	}
	ruleSortLoop = rule{
		id: "VXA214", name: "sort-in-loop", severity: report.Warning,
		message: "a collection declared outside the loop is sorted on every iteration",
		hint:    "sort once before the loop, or keep the collection ordered with slices.BinarySearch and insert",
		why:     "each iteration pays n log n for an ordering that changes little or not at all",
		doc:     "sort.* or slices.Sort* on a collection declared outside the enclosing loop, proven by the same scaling probe as VXA210.",
	}
	ruleCopyLoop = rule{
		id: "VXA215", name: "copy-per-iteration", severity: report.Warning,
		message: "a slice or map declared outside the loop is copied on every iteration",
		hint:    "clone once before the loop, read the original when no one mutates it, or presize one buffer and reuse it",
		why:     "each iteration copies every element, so the loop is quadratic",
		doc:     "slices.Clone, maps.Clone or append to an empty slice of a collection declared outside the loop, proven by the same scaling probe as VXA210.",
	}
	ruleRepeatedCall = rule{
		id: "VXA216", name: "repeated-call", severity: report.Warning,
		message: "a call with identical arguments is repeated on every iteration of a loop",
		hint:    "hoist the call out of the loop and reuse its result",
		why:     "the callee does the same work each time and returns the same result",
		doc:     "A call of a looping or heavy function with loop-invariant arguments inside a loop, proven by counting calls with identical arguments at sizes n, 2n, 4n and 8n: reported only when the count grows with n.",
	}
)

var ruleSuperlinear = rule{
	id: "VXA217", name: "superlinear-scaling", severity: report.Warning,
	message: "the running time grows superlinearly with the size of the input",
	hint:    "profile the function at a large input, find the scan or copy that repeats per element and replace it with an index, a set or a single pass",
	why:     "work per element grows with the input, so doubling the input more than doubles the time",
	doc:     "A function with loops, reached by the package tests, whose captured arguments are scaled together and timed at sizes n, 2n, 4n, 8n and 16n: reported only when the fitted exponent is at least 1.8 and its 95% confidence interval excludes 1.3.",
}

var ruleAccumulate = rule{
	id: "VXA218", name: "quadratic-accumulation", severity: report.Warning,
	message: "calling the function n times with distinct arguments costs quadratic time in total",
	hint:    "index the state the call searches or shifts, so each call costs the same however many calls came before",
	why:     "each call walks or copies the state that earlier calls built up, so the total grows with the square of the number of calls",
	doc:     "A function that keeps state in its receiver or in a pointer, map or slice argument, called n times in a row with distinct string and integer arguments and timed at n, 2n, 4n, 8n and 16n calls: reported only when the fitted exponent is at least 1.8 and its 95% confidence interval excludes 1.3.",
}

var allRules = []rule{ruleNestedLoop, ruleLinearSearch, ruleGrownSearch, ruleConcatLoop, ruleSortLoop, ruleCopyLoop, ruleRepeatedCall, ruleSuperlinear, ruleAccumulate}

// RuleInfo documents one rule of the package: its id, name, severity and how it is decided.
type RuleInfo struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	Severity report.Severity `json:"severity"`
	Doc      string          `json:"doc"`
}

// Rules lists the rules of the package in id order.
func Rules() []RuleInfo {
	out := make([]RuleInfo, 0, len(allRules))
	for _, r := range allRules {
		out = append(out, RuleInfo{ID: r.id, Name: r.name, Severity: r.severity, Doc: r.doc})
	}
	return out
}

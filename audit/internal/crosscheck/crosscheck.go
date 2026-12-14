// Package crosscheck compares what vxaudit claims statically about a test with what mutation measured, and lists every contradiction.
// A static no-assertion claim on a test that kills a mutant is a false positive; a covering test that kills nothing yet has no finding is a miss.
package crosscheck

import (
	"fmt"
	"path"
	"path/filepath"
	"slices"

	"github.com/versatile-sh/vxc/audit/report"
)

// Result is the contradictions between the static and the dynamic passes, and how many are false positives or misses.
type Result struct {
	Contradictions []string
	StaticFP       int
	StaticMiss     int
}

type testKey struct{ pkg, name string }

// Check cross-examines the findings of r with its mutation result; without a mutation result it finds nothing.
func Check(r *report.Report) Result {
	res := Result{Contradictions: []string{}}
	if r == nil || r.Mutation == nil {
		return res
	}
	byDir := map[string]string{}
	for _, p := range r.Mutation.Packages {
		byDir[filepath.ToSlash(p.Dir)] = p.Path
	}
	findings := map[testKey][]report.Finding{}
	for _, f := range r.Findings {
		if f.Test == "" {
			continue
		}
		k := testKey{byDir[path.Dir(f.File)], f.Test}
		findings[k] = append(findings[k], f)
	}
	res.staticFalsePositives(r.Mutation.Tests, findings)
	res.staticMisses(r.Mutation.Tests, findings)
	res.candidates(r.Mutation.Candidates, findings)
	slices.Sort(res.Contradictions)
	return res
}

func (res *Result) staticFalsePositives(tests []report.TestResult, findings map[testKey][]report.Finding) {
	for _, t := range tests {
		if t.Kills == 0 {
			continue
		}
		for _, f := range findings[testKey{t.Package, t.Name}] {
			if f.Rule == "VXA001" || f.Rule == "VXA005" {
				res.StaticFP++
				res.add("static false positive: %s flags %s.%s but it kills %d mutant(s)", f.Rule, t.Package, t.Name, t.Kills)
			}
		}
	}
}

func (res *Result) staticMisses(tests []report.TestResult, findings map[testKey][]report.Finding) {
	for _, t := range tests {
		if t.Covers > 0 && t.Kills == 0 && len(findings[testKey{t.Package, t.Name}]) == 0 {
			res.StaticMiss++
			res.add("static miss: %s.%s covers %d function(s), kills none and has no finding", t.Package, t.Name, t.Covers)
		}
	}
}

func (res *Result) candidates(cands []report.DeletionCandidate, findings map[testKey][]report.Finding) {
	for _, c := range cands {
		for _, f := range findings[testKey{c.Package, c.Test}] {
			if f.Severity == report.Error {
				res.add("inconsistent: %s.%s is a deletion candidate that kills %d mutant(s) yet carries error %s", c.Package, c.Test, c.Kills, f.Rule)
			}
		}
	}
}

func (res *Result) add(format string, args ...any) {
	res.Contradictions = append(res.Contradictions, fmt.Sprintf(format, args...))
}

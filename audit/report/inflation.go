package report

import "path"

var fillerRules = map[string]struct{}{"VXA001": {}, "VXA005": {}, "VXA007": {}, "VXA008": {}}

type fnKey struct{ pkg, name string }

// Inflation fills the coverage-inflation fields of r.Summary: the share of covered functions no test proves, and the tests that only raise coverage.
// It leaves every other field of the summary untouched and is safe to call on a report without mutation results.
func (r *Report) Inflation() {
	s := &r.Summary
	s.CoveredFunctions, s.ProvenFunctions, s.CoverageInflation, s.FillerTests = 0, 0, 0, 0
	if r.Mutation != nil {
		s.CoveredFunctions, s.ProvenFunctions = provenFunctions(r.Mutation.Mutants)
	}
	if s.CoveredFunctions > 0 {
		s.CoverageInflation = float64(s.CoveredFunctions-s.ProvenFunctions) / float64(s.CoveredFunctions)
	}
	s.FillerTests = len(fillerTests(r))
}

func provenFunctions(mutants []Mutant) (covered, proven int) {
	seen := map[fnKey]bool{}
	for i := range mutants {
		m := &mutants[i]
		switch m.Status {
		case NotCovered, Skipped, CompileError:
			continue
		}
		k := fnKey{m.Package, m.Function}
		isProof := m.Status == Killed || m.Status == TimedOut
		if _, ok := seen[k]; !ok {
			covered++
			seen[k] = false
		}
		if isProof && !seen[k] {
			proven++
			seen[k] = true
		}
	}
	return covered, proven
}

func fillerTests(r *Report) map[fnKey]struct{} {
	dirs := map[string]string{}
	if r.Mutation != nil {
		for i := range r.Mutation.Mutants {
			m := &r.Mutation.Mutants[i]
			if i > 0 && m.File == r.Mutation.Mutants[i-1].File && m.Package == r.Mutation.Mutants[i-1].Package {
				continue
			}
			dirs[path.Dir(m.File)] = m.Package
		}
	}
	out := map[fnKey]struct{}{}
	for _, f := range r.Findings {
		if _, ok := fillerRules[f.Rule]; !ok || f.Test == "" {
			continue
		}
		dir := path.Dir(f.File)
		pkg, ok := dirs[dir]
		if !ok {
			pkg = dir
		}
		out[fnKey{pkg, f.Test}] = struct{}{}
	}
	if r.Mutation != nil && r.Mutation.Matrix {
		for _, t := range r.Mutation.Tests {
			if t.Covers > 0 && t.Kills == 0 {
				out[fnKey{t.Package, t.Name}] = struct{}{}
			}
		}
	}
	return out
}

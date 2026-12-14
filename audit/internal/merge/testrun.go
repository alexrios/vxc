package merge

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/versatile-sh/vxc/audit/report"
)

func checkShards(reports []*report.Report) error {
	var first *report.Shard
	seen := map[int]bool{}
	sharded := 0
	for _, r := range reports {
		if r.Shard == nil {
			continue
		}
		sharded++
		if first == nil {
			first = r.Shard
		}
		s := r.Shard
		if s.Count != first.Count || s.Digest != first.Digest || s.MutateDigest != first.MutateDigest {
			return fmt.Errorf("merge: shards %d/%d and %d/%d planned different work", first.Index, first.Count, s.Index, s.Count)
		}
		if s.Index < 1 || s.Index > s.Count || seen[s.Index] {
			return fmt.Errorf("merge: shard %d/%d is out of range or given twice", s.Index, s.Count)
		}
		seen[s.Index] = true
	}
	if first == nil {
		return nil
	}
	if sharded != len(reports) {
		return fmt.Errorf("merge: %d of %d reports are not shards", len(reports)-sharded, len(reports))
	}
	if len(seen) != first.Count {
		var missing []int
		for i := 1; i <= first.Count; i++ {
			if !seen[i] {
				missing = append(missing, i)
			}
		}
		return fmt.Errorf("merge: shards %v of %d are missing", missing, first.Count)
	}
	return nil
}

func dedupeFindings(in []report.Finding) []report.Finding {
	seen := map[string]bool{}
	out := in[:0]
	for _, f := range in {
		raw, _ := json.Marshal(f)
		if seen[string(raw)] {
			continue
		}
		seen[string(raw)] = true
		out = append(out, f)
	}
	return out
}

func mergeRun(reports []*report.Report) *report.TestRun {
	var out *report.TestRun
	byPath := map[string]*report.TestPackage{}
	for _, r := range reports {
		t := r.Run
		if t == nil {
			continue
		}
		if out == nil {
			c := *t
			c.Packages = nil
			out = &c
		} else {
			out.Reused += t.Reused
			out.Built += t.Built
			out.PlanMS = max(out.PlanMS, t.PlanMS)
			out.BuildMS = max(out.BuildMS, t.BuildMS)
			out.RunMS = max(out.RunMS, t.RunMS)
			out.VetMS = max(out.VetMS, t.VetMS)
			out.ReportMS = max(out.ReportMS, t.ReportMS)
			out.WallMS = max(out.WallMS, t.WallMS)
		}
		for _, p := range t.Packages {
			if have, ok := byPath[p.Path]; ok {
				have.WallMS = max(have.WallMS, p.WallMS)
				have.CPUMS += p.CPUMS
				have.Failed = have.Failed || p.Failed
				have.BuildErr = firstSet(have.BuildErr, p.BuildErr)
				have.FlakyCause = firstSet(have.FlakyCause, p.FlakyCause)
				if p.Output != "" && have.Output != p.Output {
					if have.Output != "" {
						have.Output += "\n"
					}
					have.Output += p.Output
				}
				have.Tests = append(have.Tests, p.Tests...)
				continue
			}
			c := p
			c.Tests = append([]report.TestCase{}, p.Tests...)
			byPath[p.Path] = &c
		}
	}
	if out == nil {
		return nil
	}
	out.Packages = make([]report.TestPackage, 0, len(byPath))
	for _, p := range byPath {
		sort.SliceStable(p.Tests, func(i, j int) bool { return p.Tests[i].Name < p.Tests[j].Name })
		out.Packages = append(out.Packages, *p)
	}
	sort.Slice(out.Packages, func(i, j int) bool { return out.Packages[i].Path < out.Packages[j].Path })
	return out
}

func firstSet(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func mutationBlocked(reports []*report.Report, run *report.TestRun) string {
	for _, r := range reports {
		if r.MutationBlocked != "" {
			return r.MutationBlocked
		}
	}
	if reports[0].Shard == nil || run == nil {
		return ""
	}
	for _, p := range run.Packages {
		if p.Failed {
			return report.MutationBlockedByTests
		}
	}
	return ""
}

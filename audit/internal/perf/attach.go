package perf

import (
	"context"
	"fmt"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

// CheckInto runs the static performance rules and appends their findings to rep.
func CheckInto(rep *report.Report, root string, pkgs []golist.Package) error {
	found, err := Check(root, pkgs)
	rep.Findings = append(rep.Findings, found...)
	return err
}

// ProveInto measures the patches of the findings of rep, records the proofs in rep.Perf and annotates the findings with the result.
func ProveInto(ctx context.Context, rep *report.Report, root string) error {
	proofs, err := Prove(ctx, root, rep.Findings, ProveOptions{Covering: coveringOf(rep.Mutation)})
	rep.Perf = toReportPerf(proofs)
	annotate(rep, proofs)
	return err
}

func coveringOf(m *report.Mutation) func(file string, line int) []report.TestRef {
	if m == nil || len(m.Mutants) == 0 {
		return nil
	}
	return func(file string, line int) []report.TestRef {
		var near *report.Mutant
		for i := range m.Mutants {
			mu := &m.Mutants[i]
			if mu.File != file || mu.Line > line {
				continue
			}
			if near == nil || mu.Line > near.Line {
				near = mu
			}
		}
		if near == nil {
			return nil
		}
		refs := make([]report.TestRef, 0, len(near.Covering))
		for _, name := range near.Covering {
			refs = append(refs, report.TestRef{Package: near.Package, Name: name})
		}
		return refs
	}
}

func toReportPerf(proofs []Proof) []report.PerfProof {
	if len(proofs) == 0 {
		return nil
	}
	out := make([]report.PerfProof, 0, len(proofs))
	for _, p := range proofs {
		out = append(out, report.PerfProof{
			Rule: p.Rule, File: p.File, Line: p.Line,
			BeforeMS: p.BeforeMS, AfterMS: p.AfterMS, Runs: p.Runs, P: p.P,
			Significant: p.Significant, TestsPass: p.TestsPass, Note: p.Note,
		})
	}
	return out
}

func annotate(rep *report.Report, proofs []Proof) {
	for _, p := range proofs {
		line := evidenceLine(p)
		if line == "" {
			continue
		}
		for i := range rep.Findings {
			f := &rep.Findings[i]
			if f.Rule == p.Rule && f.File == p.File && f.Line == p.Line {
				f.Evidence = joinEvidence(f.Evidence, line)
			}
		}
	}
}

func evidenceLine(p Proof) string {
	switch {
	case p.Significant:
		return fmt.Sprintf("measured: before %.1f ms, after %.1f ms, p=%.4f", p.BeforeMS, p.AfterMS, p.P)
	case p.TestsPass && p.Runs > 0:
		return "measured: no measurable gain"
	}
	return ""
}

func joinEvidence(existing, line string) string {
	if existing == "" {
		return line
	}
	return strings.Join([]string{existing, line}, "; ")
}

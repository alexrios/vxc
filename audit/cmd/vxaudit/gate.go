package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/policy"
	"github.com/versatile-sh/vxc/audit/report"
)

func judge(root string, opts options, rep *report.Report, stderr io.Writer) (policy.Verdict, error) {
	path, err := policyPath(root, opts, stderr)
	if err != nil {
		return policy.Verdict{}, err
	}
	file, err := policy.Load(path)
	if err != nil {
		return policy.Verdict{}, err
	}
	baseline, err := loadBaseline(opts.baseline)
	if err != nil {
		return policy.Verdict{}, err
	}
	verdict := policy.Apply(effectivePolicy(file, opts), rep, baseline, time.Now())
	if reasons := partialReasons(opts, rep); len(reasons) > 0 {
		verdict.Reasons = append(verdict.Reasons, reasons...)
		verdict.Fail = true
	}
	if opts.updateBaseline {
		return verdict, saveBaseline(opts.baseline, baseline, rep)
	}
	return verdict, nil
}

func policyPath(root string, opts options, stderr io.Writer) (string, error) {
	if opts.policyPath != "" {
		return opts.policyPath, nil
	}
	path, former, err := policy.Resolve(root)
	if err != nil {
		return "", err
	}
	if former {
		fmt.Fprintf(stderr, "vxaudit: %s is deprecated, rename it to %s\n", policy.FormerFileName, policy.FileNameYAML)
	}
	return path, nil
}

func loadBaseline(path string) (*policy.Baseline, error) {
	if path == "" {
		return nil, nil
	}
	b, err := policy.LoadBaseline(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return b, err
}

func saveBaseline(path string, existing *policy.Baseline, rep *report.Report) error {
	next := policy.NewBaseline(rep)
	if existing != nil {
		next = policy.Ratchet(*existing, rep)
	}
	return policy.SaveBaseline(path, next)
}

func effectivePolicy(p policy.Policy, opts options) policy.Policy {
	if opts.failUnder > 0 && (p.MinScore == nil || opts.failUnder > *p.MinScore) {
		p.MinScore = &opts.failUnder
	}
	if opts.maxSurvived >= 0 && (p.MaxSurvived == nil || opts.maxSurvived < *p.MaxSurvived) {
		p.MaxSurvived = &opts.maxSurvived
	}
	return p
}

func gateOf(v policy.Verdict) *report.Gate {
	return &report.Gate{
		Fail:        v.Fail,
		Reasons:     v.Reasons,
		Waived:      v.Waived,
		Fixed:       v.Fixed,
		NewSurvived: v.NewSurvived,
		NewFindings: v.NewFindings,
	}
}

func printReasons(opts options, v policy.Verdict, stderr io.Writer) {
	for _, reason := range v.Reasons {
		fmt.Fprintf(stderr, "vxaudit: gate: %s\n", reason)
	}
}

func partialReasons(opts options, rep *report.Report) []string {
	if opts.allowPartial || rep.Mutation == nil {
		return nil
	}
	var out []string
	for _, pr := range rep.Mutation.ErroredPackages() {
		out = append(out, fmt.Sprintf("package %s: %s", pr.Path, pr.Errors[0]))
	}
	if n := rep.Mutation.NoVerdict; n > 0 {
		out = append(out, fmt.Sprintf("%d mutants without verdict (use -allow-partial to accept a partial run)", n))
	}
	return out
}

package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/policy"
	"github.com/versatile-sh/vxc/audit/report"
)

func TestParseFlagsDefaults(t *testing.T) {
	o, err := parseFlags(nil, io.Discard)
	if err != nil {
		t.Fatalf("parseFlags: %v", err)
	}
	if o.format != "pretty" || o.usdPerMinute != 0.008 || o.runs != 1000 || o.failUnder != 0 || o.maxSurvived != -1 || o.since != "" {
		t.Errorf("defaults = %+v", o)
	}
	if dir, err := os.UserCacheDir(); err == nil && o.cacheDir != filepath.Join(dir, "vxaudit") {
		t.Errorf("cacheDir = %q", o.cacheDir)
	}
	if len(o.patterns) != 1 || o.patterns[0] != "./..." {
		t.Errorf("patterns = %v", o.patterns)
	}
}

func TestParseFlagsAcceptsNewOptions(t *testing.T) {
	o, err := parseFlags([]string{"-mutate", "-format", "sarif", "-since", "HEAD~1", "-cache", "", "-fail-under", "0.8", "-max-survived", "3", "./x"}, io.Discard)
	if err != nil {
		t.Fatalf("parseFlags: %v", err)
	}
	if o.format != "sarif" || o.since != "HEAD~1" || o.cacheDir != "" || o.failUnder != 0.8 || o.maxSurvived != 3 {
		t.Errorf("options = %+v", o)
	}
}

func TestParseFlagsFileOutputDefaultsToJSON(t *testing.T) {
	o, err := parseFlags([]string{"-o", "r.json"}, io.Discard)
	if err != nil || o.format != "json" {
		t.Errorf("format = %q, err = %v", o.format, err)
	}
}

func TestParseFlagsRejectsInvalid(t *testing.T) {
	cases := map[string][]string{
		"format":        {"-format", "xml"},
		"fail-under":    {"-mutate", "-fail-under", "1.5"},
		"max-survived":  {"-mutate", "-max-survived", "-5"},
		"needs mutate":  {"-fail-under", "0.5"},
		"needs mutate2": {"-max-survived", "0"},
		"select":        {"-select", "some"},
		"prune":         {"-prune"},
		"oracle":        {"-oracle", "3"},
		"oracle neg":    {"-mutate", "-oracle", "-1"},
	}
	for name, args := range cases {
		if _, err := parseFlags(args, io.Discard); err == nil {
			t.Errorf("%s: %v accepted, want error", name, args)
		}
	}
}

func TestEffectivePolicyStricterWins(t *testing.T) {
	min, max := 0.9, 5
	file := policy.Policy{MinScore: &min, MaxSurvived: &max}
	got := effectivePolicy(file, options{failUnder: 0.5, maxSurvived: 2})
	if *got.MinScore != 0.9 || *got.MaxSurvived != 2 {
		t.Errorf("min %v max %v, want 0.9 and 2", *got.MinScore, *got.MaxSurvived)
	}
	got = effectivePolicy(policy.Policy{}, options{failUnder: 0.7, maxSurvived: -1})
	if *got.MinScore != 0.7 || got.MaxSurvived != nil {
		t.Errorf("inline policy = %+v", got)
	}
}

func TestInlinePolicyGate(t *testing.T) {
	survived := func() *report.Report {
		r := &report.Report{Mutation: &report.Mutation{Mutants: []report.Mutant{
			{Key: "a", Status: report.Survived}, {Key: "b", Status: report.Survived}, {Key: "c", Status: report.Killed}, {Key: "d", Status: report.Killed}}}}
		r.Summarize()
		return r
	}
	errored := &report.Report{Findings: []report.Finding{{Rule: "VXA001", Severity: report.Error}}}
	tests := []struct {
		name string
		rep  *report.Report
		opts options
		want bool
	}{
		{"survivors alone pass", survived(), options{maxSurvived: -1}, false},
		{"error finding fails", errored, options{maxSurvived: -1}, true},
		{"score below fails", survived(), options{maxSurvived: -1, failUnder: 0.7}, true},
		{"score above passes", survived(), options{maxSurvived: -1, failUnder: 0.5}, false},
		{"too many survivors fail", survived(), options{maxSurvived: 1}, true},
		{"survivors within cap pass", survived(), options{maxSurvived: 2}, false},
	}
	for _, tt := range tests {
		v := policy.Apply(effectivePolicy(policy.Policy{}, tt.opts), tt.rep, nil, time.Now())
		if v.Fail != tt.want {
			t.Errorf("%s: fail = %t, want %t (%v)", tt.name, v.Fail, tt.want, v.Reasons)
		}
	}
}

func TestParseFlagsEnterprise(t *testing.T) {
	o, err := parseFlags([]string{"-shard", "2/5", "-baseline", "b.json", "-update-baseline", "-owners=false", "-deterministic"}, io.Discard)
	if err != nil || o.shard != "2/5" || !o.updateBaseline || o.owners || !o.deterministic {
		t.Errorf("options = %+v, err = %v", o, err)
	}
	for _, args := range [][]string{{"-shard", "6/5"}, {"-shard", "x"}, {"-update-baseline"}} {
		if _, err := parseFlags(args, io.Discard); err == nil {
			t.Errorf("%v accepted, want error", args)
		}
	}
}

func TestLoadBaselineMissingIsNone(t *testing.T) {
	b, err := loadBaseline(filepath.Join(t.TempDir(), "none.json"))
	if b != nil || err != nil {
		t.Errorf("baseline = %v, err = %v", b, err)
	}
}

func TestSaveBaselineCreatesThenRatchets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "b.json")
	rep := &report.Report{Mutation: &report.Mutation{Mutants: []report.Mutant{{Key: "a", Status: report.Survived}, {Key: "b", Status: report.Survived}}}}
	if err := saveBaseline(path, nil, rep); err != nil {
		t.Fatalf("create: %v", err)
	}
	b, err := loadBaseline(path)
	if err != nil || len(b.Survived) != 2 {
		t.Fatalf("baseline = %+v, err = %v", b, err)
	}
	rep.Mutation.Mutants = rep.Mutation.Mutants[:1]
	if err := saveBaseline(path, b, rep); err != nil {
		t.Fatalf("ratchet: %v", err)
	}
	if b, _ = loadBaseline(path); len(b.Survived) != 1 {
		t.Errorf("after ratchet = %+v", b)
	}
}

func TestWriteReportFormats(t *testing.T) {
	rep := &report.Report{Findings: []report.Finding{{Rule: "VXA001", Severity: report.Error, File: "a_test.go", Line: 1, Message: "m"}}}
	for format, marker := range map[string]string{"sarif": `"version": "2.1.0"`, "agent": `"kind":"finding"`, "json": `"findings"`, "text": "VXA001", "pretty": "VXA001", "md": "# vxaudit report", "ai": "# vxaudit ai v1"} {
		var b strings.Builder
		if err := writeReport(&b, rep, format, nil, report.RenderOptions{}); err != nil || !strings.Contains(b.String(), marker) {
			t.Errorf("%s: err = %v, output %q lacks %q", format, err, b.String(), marker)
		}
	}
}

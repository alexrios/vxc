package main

import (
	"context"
	"io"
	"path/filepath"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

func TestPerfFlagFindsVXA200OnSlowFixture(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "internal", "perf", "testdata", "slow"))
	if err != nil {
		t.Fatal(err)
	}
	o, err := parseFlags([]string{"-owners=false", "."}, io.Discard)
	if err != nil {
		t.Fatalf("parseFlags: %v", err)
	}
	rep, err := analyze(context.Background(), root, o)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	if !hasRule(rep.Findings, "VXA200") {
		t.Errorf("findings = %+v, want VXA200", rep.Findings)
	}
	o.perf = false
	rep, err = analyze(context.Background(), root, o)
	if err != nil {
		t.Fatalf("analyze without perf: %v", err)
	}
	if hasRule(rep.Findings, "VXA200") {
		t.Errorf("-perf=false still reported VXA200")
	}
}

func hasRule(fs []report.Finding, rule string) bool {
	for _, f := range fs {
		if f.Rule == rule {
			return true
		}
	}
	return false
}

func TestPerfFlagDefaults(t *testing.T) {
	o, err := parseFlags(nil, io.Discard)
	if err != nil || !o.perf || o.perfProve || o.thorough {
		t.Errorf("defaults perf=%t perfProve=%t thorough=%t err=%v", o.perf, o.perfProve, o.thorough, err)
	}
	o, err = parseFlags([]string{"-perf=false"}, io.Discard)
	if err != nil || o.perf {
		t.Errorf("-perf=false: perf=%t err=%v", o.perf, err)
	}
}

func TestThoroughSetsOptions(t *testing.T) {
	o, err := parseFlags([]string{"-thorough"}, io.Discard)
	if err != nil {
		t.Fatalf("parseFlags: %v", err)
	}
	if !o.mutate || !o.perfProve || !o.matrix || !o.prune || o.oracle != 50 || o.operators != "all" {
		t.Errorf("thorough = %+v", o)
	}
}

func TestThoroughKeepsExplicitOptions(t *testing.T) {
	o, err := parseFlags([]string{"-thorough", "-oracle", "3", "-operators", "cond", "-prune=false", "-perf-prove=false"}, io.Discard)
	if err != nil {
		t.Fatalf("parseFlags: %v", err)
	}
	if o.oracle != 3 || o.operators != "cond" || o.prune || o.perfProve || !o.matrix {
		t.Errorf("explicit options overridden: %+v", o)
	}
}

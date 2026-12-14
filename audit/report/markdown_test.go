package report

import (
	"bytes"
	"strings"
	"testing"
)

func TestWriteMarkdownSections(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteMarkdown(&buf, fixture()); err != nil {
		t.Fatalf("WriteMarkdown: %v", err)
	}
	got := buf.String()
	for _, want := range []string{
		"# vxaudit report\n\n## Executive summary\n\n| Metric | Value |\n| --- | --- |\n| Mutation score | 50.0% (1 killed, 1 survived) |",
		"| Pseudo-tested functions | 1 |",
		"| Removable tests | 1 (120 ms per run) |",
		"| CI cost saved per month | $0.12 |",
		"## Fix first",
		"| 1 | remove TestOld (pkg) | saves 120 ms per run |",
		"| `TestOld` | pkg | 120 ms | every kill is also made by TestParseA |",
		"| `Parse` | `pkg/parse.go:12` | TestParseA, TestParseB |",
		"| Mutants re-verified | 1 of 1 still killed (proven) |",
		"| VXA002 | warning | `pkg/b_test.go:5` | sleeps for 2s |",
		"## Methodology\n\n- Operator: zero-value-return\n- Selection: cover\n- Matrix: true",
		"- Prune proof:",
		"## Cost of this run\n\n| Pass | Wall | CPU | Peak RSS | Items |",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}
}

func TestWriteMarkdownEscapesPipes(t *testing.T) {
	r := fixture()
	r.Findings[1].Message = "a|b"
	var buf bytes.Buffer
	_ = WriteMarkdown(&buf, r)
	if !strings.Contains(buf.String(), "a\\|b") {
		t.Errorf("pipe not escaped:\n%s", buf.String())
	}
}

func evidenceFixture() (*Report, *Gate) {
	r := fixture()
	r.Mutation.Oracle = &Oracle{Checked: 3, Agree: 2, Disagree: 1, Mismatches: []string{"pkg.Parse: switch killed, source survived"}}
	r.Mutation.Packages = []PackageResult{{Flaky: 1}, {Flaky: 2}}
	return r, &Gate{Fail: true, Reasons: []string{"VXA001: 1 failing findings"}, Waived: 2, Fixed: 3, NewSurvived: 1, NewFindings: 1}
}

func TestWriteMarkdownGateEvidence(t *testing.T) {
	r, g := evidenceFixture()
	var buf bytes.Buffer
	if err := WriteMarkdownGate(&buf, r, g); err != nil {
		t.Fatalf("WriteMarkdownGate: %v", err)
	}
	got := buf.String()
	for _, want := range []string{
		"| Oracle agreement | 2 of 3 verdicts agree |",
		"| Flaky excluded | 3 |",
		"| Cache hits | 2 |",
		"| Prune proof | 1 mutants verified, 1 still killed, proven yes |",
		"| Policy verdict | fail (waived 2, fixed since baseline 3, new survived 1, new findings 1) |",
		"- Oracle mismatch: pkg.Parse: switch killed, source survived",
		"- Gate: VXA001: 1 failing findings",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}
}

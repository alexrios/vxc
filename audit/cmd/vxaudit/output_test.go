package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

func detailReport() *report.Report {
	rep := &report.Report{
		Root:     "/repo",
		Findings: []report.Finding{{Rule: "VXA001", Name: "no-assert", Severity: report.Error, File: "/repo/pkg/a_test.go", Line: 10, Test: "TestA", Message: "test asserts nothing", Hint: "add an assertion"}},
		Mutation: &report.Mutation{
			Operator: "zero-value-return",
			Mutants: []report.Mutant{
				{ID: 1, Function: "Parse", File: "/repo/pkg/parse.go", Line: 12, Status: report.Survived, Covering: []string{"TestParseA"}},
				{ID: 2, Function: "Render", File: "/repo/pkg/render.go", Line: 3, Status: report.Killed, KilledBy: []string{"TestRender"}},
			},
		},
	}
	rep.Summarize()
	rep.ApplyCost(0.06, 1000)
	return rep
}

func emitWith(t *testing.T, args []string, rep *report.Report) string {
	t.Helper()
	opts, err := parseFlags(args, &bytes.Buffer{})
	if err != nil {
		t.Fatalf("parseFlags(%v): %v", args, err)
	}
	var b bytes.Buffer
	if err := emit(opts, rep, nil, &b); err != nil {
		t.Fatalf("emit(%v): %v", args, err)
	}
	return b.String()
}

func TestParseFlagsDetailAndQuiet(t *testing.T) {
	opts, err := parseFlags([]string{"-format", "html", "-detail", "summary", "-q"}, &bytes.Buffer{})
	if err != nil {
		t.Fatalf("parseFlags: %v", err)
	}
	if opts.format != "html" || opts.detail != "summary" || !opts.quiet {
		t.Errorf("parsed format=%q detail=%q quiet=%v", opts.format, opts.detail, opts.quiet)
	}
	def, err := parseFlags(nil, &bytes.Buffer{})
	if err != nil || def.detail != report.DetailNormal || def.quiet {
		t.Errorf("defaults detail=%q quiet=%v err=%v", def.detail, def.quiet, err)
	}
}

func TestParseFlagsRejectsBadDetailAndFormat(t *testing.T) {
	for _, args := range [][]string{{"-detail", "verbose"}, {"-format", "xml"}} {
		if _, err := parseFlags(args, &bytes.Buffer{}); err == nil {
			t.Errorf("parseFlags(%v) accepted an invalid value", args)
		}
	}
}

func TestQuietPrintsOneLine(t *testing.T) {
	got := emitWith(t, []string{"-q"}, detailReport())
	if want := "score 50.0% killed 1/2 survived 1\n"; got != want {
		t.Errorf("-q = %q, want %q", got, want)
	}
}

func TestFullListsKilledMutants(t *testing.T) {
	rep := detailReport()
	cases := map[string]string{
		"pretty": "Killed mutants",
		"md":     "## Killed mutants",
		"agent":  `"kind":"killed-mutant"`,
	}
	for format, marker := range cases {
		full := emitWith(t, []string{"-format", format, "-detail", "full"}, rep)
		normal := emitWith(t, []string{"-format", format}, rep)
		if !strings.Contains(full, marker) {
			t.Errorf("%s full lacks %q", format, marker)
		}
		if strings.Contains(normal, marker) {
			t.Errorf("%s normal lists killed mutants", format)
		}
	}
}

func TestSummaryHasNoEmptySections(t *testing.T) {
	rep := detailReport()
	for _, format := range []string{"pretty", "md", "agent", "junit", "html", "ai", "sarif", "json"} {
		got := emitWith(t, []string{"-format", format, "-detail", "summary"}, rep)
		for _, noise := range []string{"0 items", "(0)", "## Fix first", "## Smells", "## Killed", "Fix first", "Tests that prove nothing"} {
			if format == "md" || format == "pretty" {
				if strings.Contains(got, noise) {
					t.Errorf("%s summary contains %q:\n%s", format, noise, got)
				}
			}
		}
	}
}

func TestSummaryGoldenPretty(t *testing.T) {
	got := emitWith(t, []string{"-format", "pretty", "-detail", "summary"}, detailReport())
	if want := "vxaudit  ACTION NEEDED  1 smell | score 50% | 1 pseudo-tested function | coverage inflation 50%\n"; got != want {
		t.Errorf("pretty summary = %q, want %q", got, want)
	}
}

func TestSummaryGoldenAgent(t *testing.T) {
	got := emitWith(t, []string{"-format", "agent", "-detail", "summary"}, detailReport())
	if want := `{"kind":"summary","rule":"","file":"","line":0,"test":"","function":"","why":"1 of 2 mutants killed, 1 survived, 1 findings","prompt":"","evidence":"mutation score 50.0%","expected_gain":""}` + "\n"; got != want {
		t.Errorf("agent summary = %q, want %q", got, want)
	}
}

func TestSummaryGoldenMarkdown(t *testing.T) {
	got := emitWith(t, []string{"-format", "md", "-detail", "summary"}, detailReport())
	want := "# vxaudit report\n\n## Executive summary\n\n| Metric | Value |\n| --- | --- |\n| Mutation score | 50.0% (1 killed, 1 survived) |\n| Pseudo-tested functions | 1 |\n| Smells | 1 |\n\n"
	if got != want {
		t.Errorf("md summary = %q, want %q", got, want)
	}
}

func TestSummaryGoldenJUnit(t *testing.T) {
	got := emitWith(t, []string{"-format", "junit", "-detail", "summary"}, detailReport())
	want := "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<testsuites name=\"vxaudit\" tests=\"0\" failures=\"0\" errors=\"0\" skipped=\"0\" time=\"0.000\"></testsuites>\n"
	if got != want {
		t.Errorf("junit summary = %q, want %q", got, want)
	}
}

func TestSummaryGoldenHTML(t *testing.T) {
	got := emitWith(t, []string{"-format", "html", "-detail", "summary"}, detailReport())
	for _, want := range []string{"<h2>Summary</h2>", "<tr><th>Mutation score</th><td>50.0%</td></tr>", "<tr><th>Pseudo-tested functions</th><td>1</td></tr>"} {
		if !strings.Contains(got, want) {
			t.Errorf("html summary lacks %q", want)
		}
	}
	for _, absent := range []string{"<h2>Packages</h2>", "<h2>Findings</h2>", "<h2>Survived", "<td>0</td>"} {
		if strings.Contains(got, absent) {
			t.Errorf("html summary contains %q", absent)
		}
	}
}

func TestSummaryGoldenAI(t *testing.T) {
	got := emitWith(t, []string{"-format", "ai", "-detail", "summary"}, detailReport())
	want := "# vxaudit ai v1 k=kind f=file:line t=test fn=function g=gain_ms p=prompt\nk=summary score=50.0% mutants=2 killed=1 survived=1 findings=1\n"
	if got != want {
		t.Errorf("ai summary = %q, want %q", got, want)
	}
}

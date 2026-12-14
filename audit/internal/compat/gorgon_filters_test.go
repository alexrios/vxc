package compat

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestGorgonFiltersFollowTheDocumentedRules(t *testing.T) {
	at := func(file, fn, op string) Mutant { return Mutant{File: file, Function: fn, Operator: op} }
	g := Gorgon{
		Exclude:  []string{"*_gen.go"},
		Skip:     []string{"vendor/"},
		SkipFunc: []string{"core/calc.go:Skipped"},
		DirRules: []DirRule{
			{Dir: "internal/core", Whitelist: []string{"arithmetic_flip"}},
			{Dir: "internal/api", Blacklist: []string{"all"}},
			{Dir: "internal", Blacklist: []string{"condition_negation"}},
		},
	}
	cases := []struct {
		m    Mutant
		keep bool
		why  string
	}{
		{at("pkg/a.go", "F", "arith"), true, "no rule matches"},
		{at("pkg/a_gen.go", "F", "arith"), false, "exclude glob on the base name"},
		{at("vendor/x/y.go", "F", "arith"), false, "skip prefix"},
		{at("core/calc.go", "Skipped", "arith"), false, "skip_func"},
		{at("core/calc.go", "Kept", "arith"), true, "other function of the same file"},
		{at("internal/core/a.go", "F", "arith"), true, "whitelisted operator"},
		{at("internal/core/a.go", "F", "cond"), false, "operator outside the whitelist"},
		{at("internal/api/a.go", "F", "arith"), false, "blacklist all"},
		{at("internal/other/a.go", "F", "cond"), false, "shorter prefix blacklists the operator"},
		{at("internal/other/a.go", "F", "arith"), true, "shorter prefix allows the rest"},
	}
	for _, c := range cases {
		if got := g.Keeps(c.m); got != c.keep {
			t.Errorf("%s: Keeps(%+v) = %v, want %v", c.why, c.m, got, c.keep)
		}
	}
	if (Gorgon{Include: []string{"pkg/*.go"}}).Keeps(at("other/a.go", "F", "arith")) {
		t.Error("include keeps only the matching files")
	}
}

func TestGorgonHTMLReportIsWrittenToIndexInTheOutputDirectory(t *testing.T) {
	run := goldenRun(t)
	Gorgon{}.prepare(run)
	t.Chdir(t.TempDir())
	if err := (Gorgon{Outputs: []string{"html:report"}}).writeOutputs(run, run.GorgonStats()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join("report", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<title>Gorgon Mutation Report</title>", `class="code-line line-survived"`, `class="mutant-status survived"`, `class="mutant-popup"`, `onclick="togglePopup(event, this)"`, `class="tree-node tree-file" onclick="showFile(`, "function toggleDir(", "function showFile("} {
		if !strings.Contains(string(data), want) {
			t.Errorf("html lacks %q", want)
		}
	}
	stats := run.GorgonStats()
	scoreRe := regexp.MustCompile(`<span class="stat-value score [^"]*">([\d.]+)%</span>`)
	if m := scoreRe.FindStringSubmatch(string(data)); m == nil || m[1] != fmt.Sprintf("%.2f", stats.Score) {
		t.Errorf("score span %v, want %.2f", m, stats.Score)
	}
	for label, want := range map[string]int{"Killed": stats.Killed, "Survived": stats.Survived, "Compile Errors": stats.CompileErrors, "Runtime Errors": stats.RuntimeErrors, "Timeout": stats.Timeout, "Untested": stats.Untested, "Invalid": stats.Invalid, "Total": stats.Total} {
		re := regexp.MustCompile(`<span class="stat-label">` + label + `:</span>\s*<span class="stat-value">(\d+)</span>`)
		if m := re.FindStringSubmatch(string(data)); m == nil || m[1] != strconv.Itoa(want) {
			t.Errorf("stat %s = %v, want %d", label, m, want)
		}
	}
}

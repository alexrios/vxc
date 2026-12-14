package compat

import (
	"strings"
	"testing"
)

func TestMutestingHTMLFollowsThePeerReportLayout(t *testing.T) {
	rep := mutestingReport{
		Stats: mutestingStats{TotalMutantsCount: 4, KilledCount: 3, EscapedCount: 1, Msi: 0.857142},
		Escaped: []mutestingMutant{
			{Mutator: mutestingMutator{MutatorName: "branch/if", OriginalFilePath: "b/b.go"}, Diff: "--- Original\n+++ New\n@@ -1 +1 @@\n-a < b\n+a <= b"},
			{Mutator: mutestingMutator{MutatorName: "arithmetic/base", OriginalFilePath: "a/a.go"}, Diff: "-x\n+<y>"},
		},
	}
	out := string(MutestingHTML(rep))
	for _, want := range []string{
		"<title>Mutation Testing Report</title>",
		`<div class="stat-card total">`, `<div class="stat-value">4</div>`, `<div class="stat-label">Total Mutants</div>`,
		`<div class="stat-card msi">`, `<div class="stat-value">85.71%</div>`,
		`<span>📄 a/a.go</span>`, `🧬 1 mutants`, `⚡ Mutator: arithmetic/base`,
		`<div class="diff-line removed">-x</div>`, `<div class="diff-line added">&#43;&lt;y&gt;</div>`, `<div class="diff-line unchanged">@@ -1 &#43;1 @@</div>`,
		`onclick="expandAll()"`, `onclick="toggleFile(this)"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q", want)
		}
	}
	if strings.Index(out, "a/a.go") > strings.Index(out, "b/b.go") {
		t.Error("files are not in path order")
	}
}

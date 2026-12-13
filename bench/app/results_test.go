package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/bench/measure"
)

const resultsHistory = `{"date":"2026-11-22","session":"s1","tool":"peer","corpus":"cobra","mode":"warm","runs":3,"median_s":2,"cpu_s":4,"note":"n","rules":[],"source":"vxbench compare","baseline_tool":null}
{"date":"2026-11-22","session":"s1","tool":"vxlint","corpus":"cobra","mode":"warm","runs":3,"median_s":0.5,"cpu_s":1,"note":"n","rules":[],"source":"vxbench compare","baseline_tool":"peer","ratio":4}
`

func resultsTree(t *testing.T, results string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		historyFile:                      resultsHistory,
		tablesFile:                       `{"tables":[{"id":"t1","where":{"session":"s1"},"pairs":true,"columns":[["Corpus","corpus"],["Peer s","peer.median_s","%.1f"],["Ratio","ratio","%.1fx"],["CPU over vxlint","rel:vxlint:cpu_s","%.1fx"]]}]}`,
		resultsFile:                      results,
		dataFile:                         `{"rows":[{"session":"s1","median_s":1}]}`,
		"docs/benchmarks/methodology.md": "",
		"docs/benchmarks/README.md":      "",
	}
	for name, body := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func runResults(t *testing.T, root string, args ...string) (string, error) {
	t.Helper()
	var out, errOut strings.Builder
	err := resultsCmd(append([]string{"-root", root, "-base", "none"}, args...), &out, &errOut)
	return out.String(), err
}

func TestResultsGeneratesThePairedTableWithRecordIDs(t *testing.T) {
	root := resultsTree(t, "# R\n\n## A\n\nSession `s1`.\n\n<!-- table:t1 -->\n<!-- /table -->\n")
	if _, err := runResults(t, root); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(root, resultsFile))
	recs, _ := measure.ReadHistory(filepath.Join(root, historyFile))
	want := "| cobra | 2.0 | 4.0x | 1.0x | `" + recs[1].ID + "` / `" + recs[0].ID + "` legacy |"
	if !strings.Contains(string(raw), want) {
		t.Fatalf("results.md lacks %q:\n%s", want, raw)
	}
	if _, err := runResults(t, root, "-check"); err != nil {
		t.Fatalf("check after generation: %v", err)
	}
}

func TestResultsCheckFailsOnAHandTypedTableAnUnknownSessionAndAStaleBlock(t *testing.T) {
	root := resultsTree(t, "## A\n\nSession `nope`.\n\n| x | y |\n|---|---|\n| 1 | 2 |\n\n<!-- table:t1 -->\nold\n<!-- /table -->\n")
	_, err := runResults(t, root, "-check")
	if err == nil {
		t.Fatal("check passed")
	}
	for _, want := range []string{"is stale", "has no record", `cites session "nope"`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error lacks %q: %v", want, err)
		}
	}
}

func TestResultsCheckAcceptsAnUnbackedTableAndListsItForRemeasure(t *testing.T) {
	root := resultsTree(t, "## A\n\n<!-- unbacked: no raw file -->\n| x |\n|---|\n\n## R\n\n<!-- table:remeasure -->\n<!-- /table -->\n")
	if _, err := runResults(t, root); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(root, resultsFile))
	if !strings.Contains(string(raw), "| A | no raw file |") || !strings.Contains(string(raw), "| `s1` | 2 |") {
		t.Fatalf("re-measure list incomplete:\n%s", raw)
	}
	if _, err := runResults(t, root, "-check"); err != nil {
		t.Fatal(err)
	}
}

func TestDataObjectsWithMeasuredNumbersNeedASession(t *testing.T) {
	var out []string
	walkData(map[string]any{"a": map[string]any{"warm_s": 1.0}, "b": map[string]any{"session": "s1", "rows": []any{map[string]any{"cpu_s": 2.0}}}, "c": map[string]any{"unbacked": "why", "rss_mb": 3.0}}, "", false, map[string]bool{"s1": true}, &out)
	if len(out) != 1 || !strings.Contains(out[0], ".a holds measured numbers") {
		t.Fatalf("got %v", out)
	}
}

func TestRecordsAfterTheCutoffMustCarryTheReproductionFields(t *testing.T) {
	late := measure.Record{ID: "x", Row: measure.Row{Date: "2026-11-23", Session: "s", Tool: "t", Corpus: "c", Mode: "warm", Source: "vxbench compare"}}
	if got := checkRecords([]measure.Record{late}); len(got) != 1 {
		t.Fatalf("got %v", got)
	}
	v2 := late
	v2.Row.V = measure.Recorded
	if got := checkRecords([]measure.Record{v2}); len(got) != 1 || !strings.Contains(got[0], "lacks") {
		t.Fatalf("got %v", got)
	}
}

func TestResultsCheckRefusesARatioBetweenUnequalCacheStates(t *testing.T) {
	rec := func(id, tool, cache string, base any) entry {
		return entry{id: id, fields: map[string]any{"id": id, "tool": tool, "session": "s1", "corpus": "kubernetes", "mode": "lint", "note": "n", "rules": []any{}, "cpu_s": 2.0, "cache": cache, "baseline_tool": base}}
	}
	tf := tableFile{Tables: []TableSpec{{ID: "t1", Where: map[string]any{"session": "s1"}, Columns: [][]string{{"CPU over peer", "rel:peer:cpu_s"}}}}}
	equal := []entry{rec("a", "peer", "result=cold build=warm", nil), rec("b", "vxlint", "result=none", "peer")}
	if out := checkRatioCaches(tf, equal); len(out) != 0 {
		t.Fatalf("equal caches refused: %v", out)
	}
	unequal := []entry{rec("a", "peer", "result=none build=cold", nil), rec("b", "vxlint", "result=warm build=warm", "peer")}
	out := checkRatioCaches(tf, unequal)
	if len(out) != 2 || !strings.Contains(out[0], `cache is "result=warm build=warm" and the other side's is "result=none build=cold"`) || !strings.Contains(out[1], "column CPU over peer of table t1") {
		t.Fatalf("unequal caches not refused as a ratio and a rel column: %v", out)
	}
	undeclared := []entry{rec("a", "peer", "", nil), rec("b", "vxlint", "result=none", "peer")}
	undeclared[0].fields["cache"] = nil
	if out := checkRatioCaches(tf, undeclared); len(out) != 2 {
		t.Fatalf("a side without a declared cache state was not refused: %v", out)
	}
	unequal[0].invalid = "cold peer"
	if out := checkRatioCaches(tf, unequal); len(out) != 0 {
		t.Fatalf("a side marked invalid still refused: %v", out)
	}
}

func TestResultsCheckRefusesAPreRenameNameWithoutACorrectionAndAnEmptyGrid(t *testing.T) {
	old := measure.Record{ID: "a", Row: measure.Row{Date: "2026-11-22", Session: "s", Tool: "gvlint", Corpus: "c", Mode: "warm", Source: "backfill"}}
	if got := checkRenames([]measure.Record{old}); len(got) != 1 || !strings.Contains(got[0], "no correction row") {
		t.Fatalf("got %v", got)
	}
	fix := measure.Record{ID: "b", Row: measure.Row{Date: "2026-12-12", Session: "s", Tool: "vxlint", Corpus: "c", Mode: "warm", Source: "correction", Corrects: []string{"a"}, Note: "n"}}
	if got := checkRenames([]measure.Record{old, fix}); got != nil {
		t.Fatalf("got %v", got)
	}
	root := t.TempDir()
	if got := checkGrid(root); got != nil {
		t.Fatalf("no file: %v", got)
	}
	if err := os.MkdirAll(filepath.Join(root, "docs", "benchmarks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, gridFile), []byte(`{"rows":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := checkGrid(root); len(got) != 1 {
		t.Fatalf("empty grid: %v", got)
	}
}

func TestRowsAfterTheCoreCutoffMustBeCoreAndUsePostRenameNames(t *testing.T) {
	base := measure.Row{Date: "2026-12-13", Session: "s", Tool: "vxlint", Corpus: "c", Mode: "warm", Source: "vxbench compare"}
	if got := checkRecords([]measure.Record{{ID: "x", Row: base}}); len(got) == 0 || !strings.Contains(strings.Join(got, "\n"), "measure/1 core") {
		t.Fatalf("got %v", got)
	}
	old := base
	old.Tool = "gvlint"
	if err := old.Validate(); err == nil || !strings.Contains(err.Error(), "pre-rename") {
		t.Fatalf("err = %v", err)
	}
	core := base
	core.V, core.Schema = measure.Core, measure.CoreSchema
	if m := core.Missing(); !slices.Contains(m, "instructions") || !slices.Contains(m, "samples.peak_rss_bytes") {
		t.Fatalf("missing = %v", m)
	}
	core.Debug = &measure.DebugRef{Bundle: "b"}
	if m := core.Missing(); !slices.Contains(m, "debug.report_sha256") {
		t.Fatalf("missing = %v", m)
	}
}

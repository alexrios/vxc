package prof

import (
	"bytes"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

func detailOutput() *Output {
	top := []FuncStat{{Name: "a"}, {Name: "b"}, {Name: "c"}, {Name: "d"}, {Name: "e"}, {Name: "f"}, {Name: "g"}}
	o := NewOutput()
	o.Mode = ModeLabeled
	o.Tests = []*TestProfile{
		{Package: "p", Name: "TestA", Passed: true, WallMS: []float64{4}, CPUNanos: 3e6, TopCPU: top},
		{Package: "p", Name: "TestB", WallMS: []float64{6}, CPUNanos: 1e6},
	}
	o.Verdicts = []Verdict{{Test: "p.TestA", Metric: "wall_ms", Regression: true}}
	return o
}

func render(t *testing.T, o *Output, opts report.RenderOptions) string {
	t.Helper()
	var b bytes.Buffer
	if err := WritePretty(&b, o.Apply(opts)); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestSummaryKeepsTotalsAndVerdictsOnly(t *testing.T) {
	got := render(t, detailOutput(), report.RenderOptions{Detail: report.DetailSummary})
	if !strings.Contains(got, "tests 2 failed 1 wall 10.0ms cpu 4.0ms") || !strings.Contains(got, "regressions 1") || !strings.Contains(got, "REGRESSION p.TestA") {
		t.Errorf("summary = %q", got)
	}
	if strings.Contains(got, "TestB [") {
		t.Errorf("summary lists tests: %q", got)
	}
}

func TestDetailNormalCapsFunctionsAndFullListsAll(t *testing.T) {
	o := detailOutput()
	if n := strings.Count(render(t, o, report.RenderOptions{Detail: report.DetailNormal}), "  cpu   flat"); n != prettyTop {
		t.Errorf("normal cpu lines = %d, want %d", n, prettyTop)
	}
	if n := strings.Count(render(t, o, report.RenderOptions{Detail: report.DetailFull}), "  cpu   flat"); n != 7 {
		t.Errorf("full cpu lines = %d, want 7", n)
	}
}

func TestWriteQuietIsOneLine(t *testing.T) {
	var b bytes.Buffer
	if err := WriteQuiet(&b, detailOutput()); err != nil {
		t.Fatal(err)
	}
	if got := b.String(); got != "tests 2 failed 1 wall 10.0ms cpu 4.0ms alloc 0 regressions 1\n" {
		t.Errorf("quiet = %q", got)
	}
}

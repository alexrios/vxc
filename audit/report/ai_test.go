package report

import (
	"bytes"
	"strings"
	"testing"
)

func TestWriteAIOneLinePerItemByGain(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteAI(&buf, fixture()); err != nil {
		t.Fatalf("WriteAI: %v", err)
	}
	want := strings.Join([]string{
		"# vxaudit ai v1 k=kind f=file:line t=test fn=function g=gain_ms p=prompt",
		"k=proof flaky=0 prune=proven saved_ms=120 inflation=0.50 filler=1",
		`k=redundant f=pkg t=TestOld g=120 p="delete TestOld (subsumed by TestParseA) or move its unique cases there; run ex/pkg tests"`,
		"k=pseudo f=pkg/parse.go:12 t=TestParseA,TestParseB fn=Parse p=\"assert in TestParseA that fails when Parse returns zero values\"",
		"k=VXA001 f=pkg/a_test.go:10 t=TestA p=\"add an assertion\"",
		"k=VXA002 f=pkg/b_test.go:5 p=\"poll instead\"",
		"",
	}, "\n")
	if buf.String() != want {
		t.Errorf("WriteAI =\n%s\nwant\n%s", buf.String(), want)
	}
}

func TestWriteAITokenBudgetPerItem(t *testing.T) {
	r := fixture()
	r.Findings[0].Hint = strings.Repeat("long hint ", 40)
	var buf bytes.Buffer
	if err := WriteAI(&buf, r); err != nil {
		t.Fatalf("WriteAI: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")[1:]
	for _, l := range lines {
		if tokens := len(l) / 4; tokens >= 60 {
			t.Errorf("line costs ~%d tokens, want under 60: %s", tokens, l)
		}
	}
	if len(lines) != 5 {
		t.Errorf("lines = %d, want 5", len(lines))
	}
}

func TestWriteAIProofLine(t *testing.T) {
	r := fixture()
	r.Mutation.Oracle = &Oracle{Checked: 3, Agree: 3}
	r.Mutation.Packages = []PackageResult{{Flaky: 2}}
	r.Mutation.Prune.Proven = false
	var buf bytes.Buffer
	_ = WriteAI(&buf, r)
	if !strings.Contains(buf.String(), "k=proof oracle=3/3 flaky=2 prune=unproven saved_ms=") {
		t.Errorf("proof line missing:\n%s", buf.String())
	}
	r.Mutation = nil
	buf.Reset()
	_ = WriteAI(&buf, r)
	if strings.Contains(buf.String(), "k=proof") {
		t.Errorf("proof line without mutation:\n%s", buf.String())
	}
}

func TestWriteAISummaryGolden(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteAIWith(&buf, fixture(), RenderOptions{Detail: DetailSummary}); err != nil {
		t.Fatalf("WriteAIWith: %v", err)
	}
	want := "# vxaudit ai v1 k=kind f=file:line t=test fn=function g=gain_ms p=prompt\nk=summary score=50.0% mutants=2 killed=1 survived=1 findings=2\n"
	if buf.String() != want {
		t.Errorf("summary =\n%q\nwant\n%q", buf.String(), want)
	}
}

func TestWriteAIFullListsKilled(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteAIWith(&buf, fixture(), RenderOptions{Detail: DetailFull}); err != nil {
		t.Fatalf("WriteAIWith: %v", err)
	}
	if !strings.Contains(buf.String(), "k=killed f=pkg/render.go:3 fn=Render") {
		t.Errorf("full lacks the killed Render mutant:\n%s", buf.String())
	}
}

package report

import (
	"bytes"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestWritePrettySections(t *testing.T) {
	var buf bytes.Buffer
	if err := WritePretty(&buf, fixture(), false); err != nil {
		t.Fatalf("WritePretty: %v", err)
	}
	got := buf.String()
	for _, want := range []string{
		"vxaudit  ACTION NEEDED  2 smells | score 50% | 1 pseudo-tested function | 1 removable test",
		"Fix first\n  1.  remove TestOld (pkg)",
		"saves 120 ms per run",
		"Tests that prove nothing",
		"Untested behaviour (pseudo-tested)\n  Parse  pkg/parse.go:12  covered by TestParseA, TestParseB",
		"Proven prune\n  1 test removed, 1 of 1 mutants still killed (proven)\n  wall 1m00s -> 1m00s",
		"Smells\n  pkg/b_test.go:5  VXA002  sleeps for 2s",
		"Cost of this run\n  list  40 ms",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "\x1b") {
		t.Errorf("colours off but output has escapes")
	}
}

func TestWritePrettyColourAndWidth(t *testing.T) {
	r := fixture()
	r.Findings[1].Message = strings.Repeat("x", 300)
	var buf bytes.Buffer
	if err := WritePretty(&buf, r, true); err != nil {
		t.Fatalf("WritePretty: %v", err)
	}
	if !strings.Contains(buf.String(), "\x1b[1mFix first\x1b[0m") {
		t.Errorf("no bold heading:\n%s", buf.String())
	}
	plain := &bytes.Buffer{}
	_ = WritePretty(plain, r, false)
	for _, l := range strings.Split(plain.String(), "\n") {
		if utf8.RuneCountInString(l) > prettyWidth {
			t.Errorf("line over %d columns: %q", prettyWidth, l)
		}
	}
}

func TestWritePrettyCleanRun(t *testing.T) {
	r := &Report{}
	r.Summarize()
	var buf bytes.Buffer
	if err := WriteText(&buf, r); err != nil {
		t.Fatalf("WriteText: %v", err)
	}
	if got := buf.String(); got != "vxaudit  CLEAN\n" {
		t.Errorf("output = %q", got)
	}
}

func TestWritePrettyGateEvidence(t *testing.T) {
	r, g := evidenceFixture()
	var buf bytes.Buffer
	if err := WritePrettyGate(&buf, r, false, g); err != nil {
		t.Fatalf("WritePrettyGate: %v", err)
	}
	got := buf.String()
	for _, want := range []string{
		"Evidence\n  Oracle agreement",
		"2 of 3 verdicts agree",
		"Flaky excluded",
		"proven yes",
		"fail (waived 2, fixed since baseline 3, new survived 1, new findings 1)",
		"  oracle mismatch: pkg.Parse: switch killed, source survived",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}
}

func TestPrettyAndAIShowMutantsWithoutVerdict(t *testing.T) {
	r := &Report{Mutation: &Mutation{
		Packages: []PackageResult{{Path: "p/bad", Errors: []string{"build failed"}}},
		Mutants:  []Mutant{{Package: "p/bad", Status: CompileError}},
	}}
	r.Summarize()
	var pretty, ai, md strings.Builder
	if err := WritePretty(&pretty, r, false); err != nil {
		t.Fatal(err)
	}
	if err := WriteAI(&ai, r); err != nil {
		t.Fatal(err)
	}
	if err := WriteMarkdown(&md, r); err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string]string{"pretty": pretty.String(), "ai": ai.String(), "md": md.String()} {
		if !strings.Contains(got, "without verdict") && !strings.Contains(got, "no_verdict=1") {
			t.Errorf("%s output hides the mutants without verdict:\n%s", name, got)
		}
		if !strings.Contains(got, "p/bad") {
			t.Errorf("%s output hides the broken package:\n%s", name, got)
		}
	}
	if !strings.Contains(pretty.String(), "INCOMPLETE") {
		t.Errorf("pretty label:\n%s", pretty.String())
	}
}

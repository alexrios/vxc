package report

import (
	"bytes"
	"strings"
	"testing"
)

func sampleRun() *Report {
	return &Report{Run: &TestRun{Mode: "selected", Reason: "2 of 9 tests cover the change", Packages: []TestPackage{{
		Path:   "example.com/p",
		Failed: true,
		Output: "boom",
		Tests: []TestCase{
			{Name: "TestA", Status: "pass", Seconds: 0.25, Attempts: 1},
			{Name: "TestB", Status: "fail", Seconds: 0.5, Attempts: 2},
			{Name: "TestC", Status: "flaky", Seconds: 0.1, Attempts: 2},
		},
	}}}}
}

func TestJUnitListsEveryTestWithFailureAndFlakyMarks(t *testing.T) {
	var b bytes.Buffer
	if err := WriteJUnit(&b, sampleRun(), RenderOptions{}); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{`tests="3"`, `failures="1"`, `<flakyFailure`, `name="TestA"`, `time="0.250"`, "boom"} {
		if !strings.Contains(out, want) {
			t.Errorf("junit lacks %q:\n%s", want, out)
		}
	}
}

func TestMarkdownAndPrettyReportTheTestRun(t *testing.T) {
	var md, pretty bytes.Buffer
	if err := WriteMarkdownWith(&md, sampleRun(), nil, RenderOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := WritePrettyWith(&pretty, sampleRun(), false, nil, RenderOptions{}); err != nil {
		t.Fatal(err)
	}
	for name, out := range map[string]string{"md": md.String(), "pretty": pretty.String()} {
		if !strings.Contains(out, "3 tests in 1 packages, 1 failed, 1 flaky") {
			t.Errorf("%s lacks the test counts:\n%s", name, out)
		}
	}
}

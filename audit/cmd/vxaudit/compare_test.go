package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/compare"
)

func compareFixture(name string) string {
	return filepath.Join("testdata", "compare", name)
}

func TestCompareExitsOneWhenAfterHasNewFinding(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"compare", compareFixture("before.json"), compareFixture("after.json")}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit %d, want 1; stderr: %s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"WORSE", "go test wall (tests)", "VXA003  fixed 0  new 1  unchanged 0", "VXA002  fixed 1  new 0  unchanged 0"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestCompareFlagsAfterPositionalsAndJSON(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"compare", compareFixture("before.json"), compareFixture("after.json"), "-format", "json"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit %d, want 1; stderr: %s", code, stderr.String())
	}
	var res compare.Result
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("json output does not decode: %v\n%s", err, stdout.String())
	}
	if res.WallBeforeMS != 3000 || res.WallAfterMS != 1500 || res.NewFindings != 1 || res.FixedFindings != 1 {
		t.Fatalf("result = %+v", res)
	}
}

func TestCompareFailWorseFalseExitsZero(t *testing.T) {
	var stdout, stderr bytes.Buffer
	args := []string{"compare", "-fail-worse=false", compareFixture("before.json"), compareFixture("after.json")}
	if code := run(args, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, want 0; stderr: %s", code, stderr.String())
	}
}

func TestCompareSameReportIsNotWorse(t *testing.T) {
	var stdout, stderr bytes.Buffer
	before := compareFixture("before.json")
	if code := run([]string{"compare", before, before, "-format", "ai"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, want 0; stderr: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "verdict=not_worse") {
		t.Fatalf("ai output lacks verdict: %s", stdout.String())
	}
}

func TestCompareRejectsBadArguments(t *testing.T) {
	cases := map[string][]string{
		"one file":   {"compare", compareFixture("before.json")},
		"bad format": {"compare", "-format", "xml", compareFixture("before.json"), compareFixture("after.json")},
	}
	for name, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 2 {
			t.Fatalf("%s: exit %d, want 2", name, code)
		}
	}
}

func TestCompareMarkdownHasTable(t *testing.T) {
	var stdout, stderr bytes.Buffer
	run([]string{"compare", "-format", "md", "-fail-worse=false", compareFixture("before.json"), compareFixture("after.json")}, &stdout, &stderr)
	if !strings.Contains(stdout.String(), "| metric | before | after | delta |") {
		t.Fatalf("markdown lacks table:\n%s", stdout.String())
	}
}

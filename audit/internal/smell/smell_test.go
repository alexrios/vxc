package smell

import (
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

func fixture(t *testing.T, dir string, test, xtest []string) []report.Finding {
	t.Helper()
	root, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	pkg := golist.Package{
		ImportPath:   "fixture/" + dir,
		Dir:          filepath.Join(root, dir),
		TestGoFiles:  test,
		XTestGoFiles: xtest,
	}
	got, err := Check(root, []golist.Package{pkg})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func summarize(fs []report.Finding) []string {
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		out = append(out, f.Rule+" "+f.Test)
	}
	return out
}

func TestRules(t *testing.T) {
	tests := []struct {
		name  string
		dir   string
		files []string
		xtest []string
		want  []string
	}{
		{
			name:  "no assertion, empty and skip cases",
			dir:   "assertion",
			files: []string{"assertion_test.go"},
			want: []string{
				"VXA001 TestNoAssertion",
				"VXA001 TestOnlyLog",
				"VXA001 TestPrefixedHelper",
				"VXA001 TestSubtestsNoAssertion",
				"VXA005 TestEmpty",
				"VXA005 TestParallelOnly",
			},
		},
		{
			name:  "tautological assertions",
			dir:   "tautology",
			files: []string{"tautology_test.go"},
			want: []string{
				"VXA002 TestSelfCompare",
				"VXA002 TestSelfEqual",
				"VXA002 TestSelfDeepEqual",
			},
		},
		{
			name:  "sleep through an aliased import",
			dir:   "sleep",
			files: []string{"sleep_test.go", "other_test.go"},
			want:  []string{"VXA003 TestAliasedSleep"},
		},
		{
			name:  "sleep inside a deadline-bounded poll is accepted, a fixed wait is not",
			dir:   "poll",
			files: []string{"poll_test.go"},
			want: []string{
				"VXA003 TestPureWaitWithDeadline",
				"VXA003 TestUnboundedPoll",
				"VXA003 TestLoopWithoutDeadline",
				"VXA003 TestSleepInClosureOfPoll",
				"VXA003 TestSleepAfterPollLoop",
			},
		},
		{
			name:  "helpers without Helper",
			dir:   "helper",
			files: []string{"helper_test.go"},
			want:  []string{"VXA004 ", "VXA004 "},
		},
		{
			name:  "fatal in a goroutine",
			dir:   "goroutine",
			files: []string{"goroutine_test.go"},
			want: []string{
				"VXA006 TestSubtestGoroutine",
				"VXA006 TestTopGoroutine",
			},
		},
		{
			name:  "external test package only lists listed files",
			dir:   "xtest",
			xtest: []string{"xtest_test.go"},
			want:  []string{"VXA001 TestExternal"},
		},
		{
			name:  "accuracy of assertions and goroutines",
			dir:   "accuracy",
			files: []string{"accuracy_test.go", "helpers_test.go", "selfcmp_test.go"},
			want: []string{
				"VXA001 TestMustLocal",
				"VXA001 TestFixtureAndLog",
				"VXA001 TestCycle",
				"VXA006 TestWaitGroupGo",
				"VXA006 TestErrgroupGo",
				"VXA002 TestParamTyped",
				"VXA002 TestLiteralInt",
				"VXA002 TestStringSlice",
				"VXA002 TestLenSelf",
				"VXA002 TestAsserterSelf",
			},
		},
		{
			name:  "weak and mock-only assertions",
			dir:   "filler",
			files: []string{"filler_test.go"},
			want: []string{
				"VXA007 TestOnlyErrNil",
				"VXA007 TestOnlyErrNilAssigned",
				"VXA007 TestViaHelper",
				"VXA007 TestSubtestsWeak",
				"VXA007 TestTestifyNoError",
				"VXA007 TestBoundAsserterWeak",
				"VXA008 TestMockOnly",
				"VXA008 TestMockCalls",
				"VXA008 TestGomockOnly",
				"VXA007 TestRequireNoErrorCall",
				"VXA007 TestValueUnused",
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := summarize(fixture(t, tc.dir, tc.files, tc.xtest))
			if !slices.Equal(got, tc.want) {
				t.Errorf("findings = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFindingDetails(t *testing.T) {
	got := fixture(t, "sleep", []string{"sleep_test.go"}, nil)
	if len(got) != 1 {
		t.Fatalf("got %d findings, want 1", len(got))
	}
	want := report.Finding{
		Rule:     "VXA003",
		Name:     "sleep-in-test",
		Severity: report.Warning,
		File:     "sleep/sleep_test.go",
		Line:     9,
		Column:   2,
		Test:     "TestAliasedSleep",
		Message:  ruleSleep.message,
		Hint:     ruleSleep.hint,
		Evidence: "tm.Sleep(10 * tm.Millisecond)",
	}
	if !reflect.DeepEqual(got[0], want) {
		t.Errorf("finding = %+v, want %+v", got[0], want)
	}
}

func TestHelperPositions(t *testing.T) {
	got := fixture(t, "helper", []string{"helper_test.go"}, nil)
	lines := []int{got[0].Line, got[1].Line}
	if !slices.Equal(lines, []int{5, 11}) {
		t.Errorf("lines = %v, want [5 11]", lines)
	}
	for _, f := range got {
		if f.Severity != report.Warning || f.Test != "" || !strings.HasPrefix(f.Evidence, "func failIf") {
			t.Errorf("unexpected finding %+v", f)
		}
	}
}

func TestSortedAndBounded(t *testing.T) {
	all := fixture(t, "assertion", []string{"assertion_test.go"}, nil)
	all = append(all, fixture(t, "tautology", []string{"tautology_test.go"}, nil)...)
	root, _ := filepath.Abs("testdata")
	pkgs := []golist.Package{
		{Dir: filepath.Join(root, "tautology"), TestGoFiles: []string{"tautology_test.go"}},
		{Dir: filepath.Join(root, "assertion"), TestGoFiles: []string{"assertion_test.go"}},
	}
	got, err := Check(root, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(all) {
		t.Fatalf("got %d findings, want %d", len(got), len(all))
	}
	for i := 1; i < len(got); i++ {
		if compareFindings(got[i-1], got[i]) > 0 {
			t.Errorf("not sorted at %d: %+v before %+v", i, got[i-1], got[i])
		}
	}
	for _, f := range got {
		if len(f.Evidence) > maxEvidence || strings.Contains(f.File, "\\") {
			t.Errorf("bad finding %+v", f)
		}
	}
}

func TestParseError(t *testing.T) {
	root, _ := filepath.Abs("testdata")
	_, err := Check(root, []golist.Package{{Dir: root, TestGoFiles: []string{"missing_test.go"}}})
	if err == nil {
		t.Fatal("want error for a missing file")
	}
}

func TestResultTypesFromSources(t *testing.T) {
	root, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	pkg := golist.Package{
		Dir:         filepath.Join(root, "results"),
		GoFiles:     []string{"results.go"},
		TestGoFiles: []string{"results_test.go"},
	}
	got, err := Check(root, []golist.Package{pkg})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"VXA002 TestNameSelf", "VXA002 TestPairSecond", "VXA002 TestCountSelf", "VXA002 TestCountSelf"}
	if !slices.Equal(summarize(got), want) {
		t.Errorf("findings = %q, want %q", summarize(got), want)
	}
}

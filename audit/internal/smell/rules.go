package smell

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/versatile-sh/vxc/audit/report"
)

type rule struct {
	id       string
	name     string
	severity report.Severity
	message  string
	hint     string
}

var (
	ruleNoAssertion = rule{
		id:       "VXA001",
		name:     "no-assertion",
		severity: report.Error,
		message:  "test makes no assertion: it passes whatever the code does",
		hint:     "compare the result with the expected value and fail with t.Errorf or t.Fatalf",
	}
	ruleTautology = rule{
		id:       "VXA002",
		name:     "tautological-assertion",
		severity: report.Error,
		message:  "assertion compares a value with itself: it can never fail",
		hint:     "compare the result with an independently computed expected value",
	}
	ruleSleep = rule{
		id:       "VXA003",
		name:     "sleep-in-test",
		severity: report.Warning,
		message:  "test sleeps for a fixed time: it is slow and flaky",
		hint:     "wait on a channel, a condition with a deadline, or use testing/synctest instead of a fixed sleep",
	}
	ruleMissingHelper = rule{
		id:       "VXA004",
		name:     "missing-helper",
		severity: report.Warning,
		message:  "test helper fails the test without calling Helper",
		hint:     "call t.Helper() first so failures point at the caller",
	}
	ruleEmptyTest = rule{
		id:       "VXA005",
		name:     "empty-test",
		severity: report.Error,
		message:  "test has no body: it always passes",
		hint:     "write the assertion or delete the test",
	}
	ruleFatalInGoroutine = rule{
		id:       "VXA006",
		name:     "fatal-in-goroutine",
		severity: report.Error,
		message:  "test stops itself from a goroutine it did not run on: only the test goroutine may do that",
		hint:     "send the failure on a channel and call t.Fatal from the test goroutine, or use t.Error",
	}
	ruleWeakAssertion = rule{
		id:       "VXA007",
		name:     "weak-assertion",
		severity: report.Warning,
		message:  "test only checks that the call did not fail and ignores its result: a wrong result passes",
		hint:     "assert the actual value against an expected one",
	}
	ruleMockOnly = rule{
		id:       "VXA008",
		name:     "mock-only-assertion",
		severity: report.Warning,
		message:  "test only asserts mock calls: it never checks a produced value",
		hint:     "assert the produced value against an expected one, not only that the mock was called",
	}
)

var (
	assertMethods  = setOf("Error", "Errorf", "Fatal", "Fatalf", "Fail", "FailNow", "Run", "Skip", "Skipf", "SkipNow")
	failMethods    = setOf("Error", "Errorf", "Fatal", "Fatalf", "Fail", "FailNow")
	goroutineBad   = setOf("Fatal", "Fatalf", "FailNow", "SkipNow", "Skip", "Skipf")
	equalFuncs     = setOf("Equal", "EqualValues", "NotEqual", "Same", "DeepEqual")
	assertPrefixes = []string{"assert", "require", "check", "expect", "verify", "must"}
	specialPrefix  = []string{"Test", "Benchmark", "Fuzz", "Example"}
	maxEvidence    = 80
)

func setOf(names ...string) map[string]struct{} {
	m := make(map[string]struct{}, len(names))
	for _, n := range names {
		m[n] = struct{}{}
	}
	return m
}

func has(set map[string]struct{}, name string) bool {
	_, ok := set[name]
	return ok
}

func hasAssertPrefix(name string) bool {
	for _, p := range assertPrefixes {
		if len(name) >= len(p) && strings.EqualFold(name[:len(p)], p) {
			return true
		}
	}
	return false
}

func hasSpecialPrefix(name string) bool {
	for _, p := range specialPrefix {
		if rest, ok := strings.CutPrefix(name, p); ok && startsUpper(rest) {
			return true
		}
	}
	return false
}

func startsUpper(rest string) bool {
	if rest == "" {
		return true
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return !unicode.IsLower(r)
}

func clip(b []byte) string {
	s := string(b)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSpace(s)
	if len(s) <= maxEvidence {
		return s
	}
	cut := maxEvidence
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

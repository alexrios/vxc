package mcp

import (
	"encoding/json"
	"strings"

	"github.com/versatile-sh/vxc/audit/report"
)

type ruleDoc struct {
	name, what, fix string
}

var ruleDocs = map[string]ruleDoc{
	"VXA001": {"no-assertion", "The test makes no assertion, so it passes whatever the code does.", "Compare the result with the expected value and fail with t.Errorf or t.Fatalf."},
	"VXA002": {"tautological-assertion", "An assertion compares a value with itself and can never fail.", "Compare with an independently computed expected value."},
	"VXA003": {"sleep-in-test", "The test sleeps for a fixed time: slow and flaky.", "Wait on a channel or a condition with a deadline, or use testing/synctest."},
	"VXA004": {"missing-helper", "A helper fails the test without calling t.Helper.", "Call t.Helper() first so failures point at the caller."},
	"VXA005": {"empty-test", "The test has no body and always passes.", "Write the assertion or delete the test."},
	"VXA006": {"fatal-in-goroutine", "t.Fatal, FailNow or Skip is called from a goroutine other than the test goroutine.", "Send the failure on a channel and call t.Fatal from the test goroutine, or use t.Error."},
	"VXA007": {"weak-assertion", "The test only checks that the call did not fail and ignores its result: a wrong result passes.", "Assert the actual value against an expected one."},
	"VXA008": {"mock-only-assertion", "The test only asserts mock calls: it never checks a produced value.", "Assert the produced value against an expected one, not only that the mock was called."},
	"VXA009": {"order-dependent-test", "The test passes in the full suite but fails when the tests it relies on do not run before it, or when it runs alone: it uses a server, port or other state that an earlier test leaves behind.", "Start the resource inside the test or in TestMain, release it with t.Cleanup, and never rely on a leaked server or port."},
	"VXA100": {"pseudo-tested", "A function runs under tests, yet replacing its body with a zero-value return changes no result.", "Assert on the function's result or effect so a test fails when the body is gone."},
	"VXA101": {"redundant-test", "Every mutant the test kills is also killed by another test, and it costs wall time each run.", "Delete the test or merge its unique cases into the test that subsumes it."},
	"VXA200": {"regexp-compile-per-call", "A regexp with a constant pattern is compiled on every call of the function.", "Hoist the compile to a package-level var."},
	"VXA201": {"literal-regexp", "A regexp pattern is a plain literal: the regexp engine adds no value.", "Use strings.Contains, strings.HasPrefix, strings.HasSuffix or strings.ReplaceAll."},
	"VXA202": {"walk-lstat", "filepath.Walk calls Lstat on every entry.", "Use filepath.WalkDir, which hands the callback a fs.DirEntry without a stat."},
	"VXA203": {"defer-in-loop", "A defer inside a loop runs only when the function returns: resources pile up until then.", "Move the loop body into a function so each iteration releases its resource, or close explicitly."},
	"VXA204": {"string-concat-in-loop", "A string built with += in a loop copies the whole string on every iteration.", "Append to a strings.Builder and call String once after the loop."},
	"VXA205": {"sprintf-simple", "fmt.Sprintf with a single %d or %s verb does format parsing for a plain conversion.", "For %d use strconv.Itoa; for %s use the string itself."},
	"VXA210": {"quadratic-nested-loop", "Nested loops over the same collection make the function quadratic: timing it at n, 2n, 4n and 8n gives an exponent of at least 1.8.", "Index the inner collection once in a map or set, or sort it and binary search."},
	"VXA211": {"linear-search-in-loop", "A linear search runs on every iteration of a loop, and the scaling probe shows quadratic growth.", "Build a map or set of the searched collection before the loop."},
	"VXA212": {"search-in-grown-slice", "A slice grown with append is searched linearly in the same loop.", "Keep a map[T]struct{} next to the slice and test membership in the map."},
	"VXA213": {"string-concat-quadratic", "String += in a loop copies the whole string on every iteration, and the probe shows quadratic growth.", "Append to a strings.Builder, call Grow when the size is known, and call String once."},
	"VXA214": {"sort-in-loop", "A collection declared outside the loop is sorted on every iteration.", "Sort once before the loop, or keep the collection ordered."},
	"VXA215": {"copy-per-iteration", "A slice or map declared outside the loop is copied on every iteration.", "Clone once before the loop, or presize one buffer and reuse it."},
	"VXA216": {"repeated-call", "A call with identical arguments is repeated on every iteration of a loop.", "Hoist the call out of the loop and reuse its result."},
	"VXA217": {"superlinear-scaling", "The running time of a function reached by the package tests grows superlinearly when one captured argument is scaled: the fitted exponent is at least 1.8.", "Profile the function at a large input and replace the scan or copy that repeats per element with an index, a set or a single pass."},
	"VXA218": {"quadratic-accumulation", "Calling the function n times with distinct arguments costs quadratic time in total: each call walks or copies the state that earlier calls built up.", "Index the state the call searches or shifts, so each call costs the same however many calls came before."},
	"VXA900": {"expired-waiver", "A waiver in the policy file passed its expiry date and no longer silences anything.", "Fix the finding and remove the waiver, or renew it with a new date and reason."},
}

func explain(raw json.RawMessage) toolResult {
	var a struct {
		Rule string `json:"rule"`
	}
	if err := decodeArgs(raw, &a); err != nil || a.Rule == "" {
		return failed("rule is required")
	}
	id := report.CanonicalRule(strings.ToUpper(strings.TrimSpace(a.Rule)))
	d, ok := ruleDocs[id]
	if !ok {
		return failed("unknown rule %q: known rules are VXA001-VXA009, VXA100, VXA101, VXA200-VXA205, VXA210-VXA218, VXA900", a.Rule)
	}
	return text(id + " " + d.name + "\nWhy: " + d.what + "\nFix: " + d.fix)
}

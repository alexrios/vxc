package testifylint

import (
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/versatile-sh/vxc/lint/host"
)

var fixtures = mustAbs("../../../host/testdata")

func TestRegistryHoldsUpstreamCheckersInPriorityOrder(t *testing.T) {
	want := []string{
		"float-compare", "bool-compare", "empty", "negative-positive", "compares", "contains", "error-nil", "nil-compare",
		"error-is-as", "encoded-compare", "expected-actual", "len", "equal-values", "regexp", "suite-extra-assert-call",
		"suite-dont-use-pkg", "useless-assert", "formatter", "blank-import", "go-require", "require-error",
		"suite-broken-parallel", "suite-method-signature", "suite-subtest-run", "suite-thelper",
	}
	var got []string
	for _, c := range registry {
		got = append(got, c.name)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("registry = %v", got)
	}
}

func TestEnabledCheckersMirrorUpstreamFactory(t *testing.T) {
	cases := []struct {
		name string
		m    map[string]any
		want int
	}{
		{"defaults", nil, 24},
		{"enable-all", map[string]any{"enable-all": true}, 25},
		{"disable-all", map[string]any{"disable-all": true}, 0},
		{"disable-all plus enable", map[string]any{"disable-all": true, "enable": []any{"suite-thelper, len"}}, 2},
		{"disable one", map[string]any{"disable": []any{"len"}}, 23},
	}
	for _, c := range cases {
		s, err := decode(c.m)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := enabledCheckers(s); len(got) != c.want {
			t.Errorf("%s: %d checkers enabled, want %d: %v", c.name, len(got), c.want, got)
		}
	}
}

func TestNativeAnswersWhatHostedAnswers(t *testing.T) {
	for _, c := range []struct {
		pkg string
		m   map[string]any
	}{
		{"testifylint", nil},
		{"testifylintmsg", nil},
		{"testifylintset", map[string]any{"disable-all": true, "enable": []any{"expected-actual"}, "expected-actual": map[string]any{"pattern": "^expected"}}},
	} {
		a, err := Configure(c.m)
		if err != nil {
			t.Fatalf("%s: %v", c.pkg, err)
		}
		analysistest.Run(t, fixtures, a, c.pkg)
	}
}

func TestConfigureRejectsWhatHostedRejects(t *testing.T) {
	for _, m := range []map[string]any{
		{"enable": []any{"nosuch"}},
		{"expected-actual": map[string]any{"pattern": "("}},
		{"suite-extra-assert-call": map[string]any{"mode": "nosuch"}},
	} {
		if _, err := Configure(m); err == nil {
			t.Errorf("%v was accepted", m)
		}
	}
}

func mustAbs(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		panic(err)
	}
	return abs
}

func TestBoolCompareFixtureMatchesHosted(t *testing.T) {
	m := map[string]any{"disable-all": true, "enable": []any{"bool-compare"}}
	native, err := Configure(m)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(host.Linters, func(l host.Linter) bool { return l.Name == linterName })
	hosted, err := host.Linters[i].Configure(m)
	if err != nil {
		t.Fatal(err)
	}
	requireSameFindings(t, native, hosted, fixtures, "testifylintbool")
}

func TestConflictingCheckerSettingsMatchHosted(t *testing.T) {
	i := slices.IndexFunc(host.Linters, func(l host.Linter) bool { return l.Name == linterName })
	for _, m := range []map[string]any{
		{"enable-all": true, "disable-all": true},
		{"enable-all": true, "enable": []any{"len"}},
		{"disable-all": true, "disable": []any{"len"}},
		{"disable-all": true},
		{"enable": []any{"len,empty"}, "disable": []any{"empty"}},
	} {
		_, want := host.Linters[i].Configure(m)
		_, got := Configure(m)
		if want == nil || got == nil || got.Error() != want.Error() {
			t.Errorf("%v: native error %v, hosted error %v", m, got, want)
		}
	}
}

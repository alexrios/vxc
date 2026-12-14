package host_test

import (
	"bytes"
	"slices"
	"sync"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/versatile-sh/vxc/lint/host"
	"github.com/versatile-sh/vxc/lint/host/internal/shared"
)

func gosecLinter(t *testing.T) host.Linter {
	t.Helper()
	i := slices.IndexFunc(host.Linters, func(l host.Linter) bool { return l.Name == "gosec" })
	if i < 0 {
		t.Fatal("gosec is not hosted")
	}
	return host.Linters[i]
}

func TestGosecSettings(t *testing.T) {
	cases := []struct {
		pkg      string
		settings map[string]any
	}{
		{"gosecinclude", map[string]any{"includes": []any{"G101", "g404"}}},
		{"gosecexclude", map[string]any{"excludes": []any{"G101", "G404"}}},
		{"gosecseverity", map[string]any{"severity": "high"}},
		{"gosecconfidence", map[string]any{"confidence": "high"}},
		{"gosecconfig", map[string]any{"concurrency": 4, "config": map[string]any{
			"global": map[string]any{"#nosec": "#mine"},
			"G101":   map[string]any{"pattern": "(?i)example"},
			"G301":   "0777",
			"G306":   "0644",
		}}},
		{"gosecnosec", map[string]any{"config": map[string]any{"global": map[string]any{"nosec": true}}}},
		{"gosecnosecoff", map[string]any{"config": map[string]any{"global": map[string]any{"nosec": false}}}},
		{"gosecgenerated", map[string]any{}},
	}
	for _, c := range cases {
		t.Run(c.pkg, func(t *testing.T) {
			a, err := gosecLinter(t).Configure(c.settings)
			if err != nil {
				t.Fatal(err)
			}
			analysistest.Run(t, analysistest.TestData(), a, c.pkg)
		})
	}
}

func TestGosecRejectsBadSettings(t *testing.T) {
	for _, s := range []map[string]any{
		{"concurrency": -1},
		{"config": map[string]any{"global": "on"}},
		{"config": map[string]any{"G101": nil}},
		{"config": map[string]any{"g111": "x"}},
		{"config": map[string]any{"G101": map[string]any{"pattern": "("}}},
		{"config": map[string]any{"G117": map[string]any{"pattern": "["}}},
	} {
		if _, err := gosecLinter(t).Configure(s); err == nil {
			t.Errorf("accepted %v", s)
		}
	}
}

func TestGosecInvalidLevelsWarnAndFallBackToLow(t *testing.T) {
	var buf bytes.Buffer
	prev := shared.Warnings
	shared.Warnings = &buf
	t.Cleanup(func() { shared.Warnings = prev })
	a, err := gosecLinter(t).Configure(map[string]any{"severity": "bogus", "confidence": "wat"})
	if err != nil {
		t.Fatal(err)
	}
	want := "gosec: The provided severity 'bogus' is invalid, use low instead. Valid options: low, medium, high\n" +
		"gosec: The provided confidence 'wat' is invalid, use low instead. Valid options: low, medium, high\n"
	if buf.String() != want {
		t.Fatalf("warnings = %q, want %q", buf.String(), want)
	}
	analysistest.Run(t, analysistest.TestData(), a, "gosec")
}

func TestGosecConfigsAreIndependentAcrossConcurrentRuns(t *testing.T) {
	l := gosecLinter(t)
	var wg sync.WaitGroup
	for n := range 6 {
		pkg, settings := "gosec", map[string]any{}
		if n%2 == 1 {
			pkg, settings = "gosecseverity", map[string]any{"severity": "high"}
		}
		a, err := l.Configure(settings)
		if err != nil {
			t.Fatal(err)
		}
		wg.Go(func() { analysistest.Run(t, analysistest.TestData(), a, pkg) })
	}
	wg.Wait()
}

func TestGosecEntropyThresholdsDoNotLeakAcrossConfigs(t *testing.T) {
	l := gosecLinter(t)
	low, err := l.Configure(map[string]any{"config": map[string]any{"G101": map[string]any{"entropy_threshold": "20", "per_char_threshold": "2.0"}}})
	if err != nil {
		t.Fatal(err)
	}
	analysistest.Run(t, analysistest.TestData(), l.Analyzer, "gosecentropy")
	analysistest.Run(t, analysistest.TestData(), low, "gosecentropylow")
}

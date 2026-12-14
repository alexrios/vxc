package predeclared

import (
	"bytes"
	"sync"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func forgetAppliedFlags() {
	predeclaredFlags.mu.Lock()
	predeclaredFlags.applied = nil
	predeclaredFlags.mu.Unlock()
}

func TestConfigureMapsTheSettingsToTheUpstreamFlags(t *testing.T) {
	forgetAppliedFlags()
	t.Cleanup(func() { resetFlags(); forgetAppliedFlags() })
	cases := []struct {
		name     string
		settings map[string]any
		pkg      string
	}{
		{"declare and shadow", map[string]any{"mode": []any{"declare", "shadow"}}, "foo"},
		{"ignore", map[string]any{"mode": []any{"shadow", "declare"}, "ignore": []any{"complex", "print", "max", "len"}}, "ign"},
		{"qualified name", map[string]any{"mode": []any{"declare", "shadow"}, "qualified-name": true}, "field"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, err := Configure(c.settings)
			if err != nil {
				t.Fatal(err)
			}
			analysistest.Run(t, analysistest.TestData(), a, c.pkg)
		})
	}
}

func TestModeFollowsTheHostedMapping(t *testing.T) {
	var buf bytes.Buffer
	prev := warnings
	warnings = &buf
	t.Cleanup(func() { warnings = prev })
	cases := []struct {
		modes []string
		want  string
	}{
		{nil, "s"},
		{[]string{"declare"}, "d"},
		{[]string{"shadow"}, "s"},
		{[]string{"declare", "shadow"}, "ds"},
		{[]string{"bogus"}, "s"},
	}
	for _, c := range cases {
		if got := predeclaredMode(c.modes); got != c.want {
			t.Errorf("predeclaredMode(%q) = %q, want %q", c.modes, got, c.want)
		}
	}
	if want := "predeclared: unsupported mode \"bogus\"\n"; buf.String() != want {
		t.Fatalf("warnings = %q, want %q", buf.String(), want)
	}
}

func TestPredeclaredSettingsAreRaceFreeAcrossConcurrentRuns(t *testing.T) {
	forgetAppliedFlags()
	t.Cleanup(func() { resetFlags(); forgetAppliedFlags() })
	var wg sync.WaitGroup
	for n := range 8 {
		pkg, settings := "foo", map[string]any{"mode": []any{"declare", "shadow"}}
		if n%2 == 0 {
			pkg, settings = "ign", map[string]any{"mode": []any{"declare", "shadow"}, "ignore": []any{"complex", "print", "max", "len"}}
		}
		a, err := Configure(settings)
		if err != nil {
			t.Fatal(err)
		}
		wg.Go(func() { analysistest.Run(t, analysistest.TestData(), a, pkg) })
	}
	wg.Wait()
}

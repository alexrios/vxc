package optionparity

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestByUnitReadsTextAndCheckstyle(t *testing.T) {
	text := Result{Stdout: "a/x.go:3:1: one (revive)\n// x\n^\nb/y.go:4: two (revive)\n2 issues:\n* revive: 2\n"}
	checkstyle := Result{Stdout: `<?xml version="1.0" encoding="UTF-8"?>

<checkstyle version="5.0">
  <file name="a/x.go">
    <error column="1" line="3" message="one" severity="error" source="revive"></error>
  </file>
  <file name="b/y.go">
    <error column="0" line="4" message="two" severity="warning" source="revive"></error>
  </file>
</checkstyle>
2 issues:
* revive: 2
`}
	for name, o := range map[string]Result{"text": text, "checkstyle": checkstyle} {
		got := byUnit(o)
		if units := slices.Sorted(maps.Keys(got)); !slices.Equal(units, []string{"a", "b"}) {
			t.Errorf("%s: units %v, want [a b]", name, units)
		}
	}
	if got := byUnit(checkstyle)["b"]; len(got) != 2 || got[1] != `    <error column="0" line="4" message="two" severity="warning" source="revive"></error>` {
		t.Errorf("checkstyle unit b holds %q", got)
	}
}

func TestCheckstyleProbeKeepsIssueSettings(t *testing.T) {
	bin := t.TempDir()
	script := `#!/bin/sh
printf '%s\n' "$@"
cat .golangci.yml
pwd >&2
`
	if err := os.WriteFile(filepath.Join(bin, "golangci-lint"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	table := Table{Output: map[string]string{"severity=warning": "checkstyle"}}
	r := Recorder{Env: os.Environ(), cache: map[string]Result{}}
	l := Linter{Name: "revive", Section: "linters"}
	for _, id := range []string{"severity=warning", "severity=error"} {
		extra := table.extra(Point{ID: id, Path: "severity"})
		got, err := r.loose(t.Context(), l, extra, nil, fixture{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		xml := id == "severity=warning"
		if got.Exit != 0 || strings.Contains(got.Stdout, "--output.text.path=stdout") == xml ||
			strings.Contains(got.Stdout, "output:\n  formats:\n    checkstyle:\n      path: stdout\n") != xml ||
			!strings.Contains(got.Stdout, "issues:\n  max-issues-per-linter: 0\n  max-same-issues: 0\n  uniq-by-line: false\n") ||
			got.Stderr != "<dir>\n" {
			t.Errorf("%s: unexpected probe result %+v", id, got)
		}
	}
}
